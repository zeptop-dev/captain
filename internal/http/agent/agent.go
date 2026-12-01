// Package agent serves the bosun-facing API under /api/agent, implementing
// bosun/pkg/agentproto.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/zeptop-dev/captain/internal/agentdownload"
	"github.com/zeptop-dev/captain/internal/agentendpoint"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zeptop-dev/captain/internal/notify"

	"github.com/zeptop-dev/captain/internal/webhook"

	"github.com/zeptop-dev/bosun/pkg/agentproto"
	"github.com/zeptop-dev/bosun/pkg/spec"

	"github.com/zeptop-dev/captain/internal/auth"
	"github.com/zeptop-dev/captain/internal/domain"
	"github.com/zeptop-dev/captain/internal/http/ratelimit"
	"github.com/zeptop-dev/captain/internal/metrics"
	"github.com/zeptop-dev/captain/internal/service"
	"github.com/zeptop-dev/captain/internal/store"
)

// Deps are the handlers' dependencies.
type Deps struct {
	Diagnostics *service.Diagnostics
	Store       *store.Store
	Addresses   *service.NodeAddresses
	Log         *slog.Logger
	State       *service.AgentState
	// BaseURL is the public panel address baked into install scripts.
	BaseURL string
	// AgentURL overrides the default installation origin without changing public links.
	AgentURL  string
	Downloads *agentdownload.Service
	// Probe takes host beats; nil ignores them.
	Probe *service.Probe
	// BosunInstaller overrides the upstream bosun install script URL (tests).
	BosunInstaller string
	// Pairs throttles pairing attempts per address (nil = unlimited).
	Pairs *ratelimit.Limiter
	// Hooks receives user.first_connected events (nil = off).
	Hooks *webhook.Hub
	// Notify reaches the admin chat for audit auto-bans (nil = off).
	Notify *notify.Notifier
	// Dyn is the dynamic speed limiter fed with every report (nil = off).
	Dyn *service.DynLimit
}

type handlers struct {
	Deps
	channels sync.Map
}

// Register mounts the agent routes.
func Register(mux *http.ServeMux, d Deps) {
	h := &handlers{Deps: d}
	mux.HandleFunc("GET /api/agent/connection-proof", h.connectionProof)
	mux.HandleFunc("POST /api/agent/connection-probe-result", h.requireNode(h.connectionProbeResult))
	mux.HandleFunc("POST /api/agent/connection-result", h.requireNode(h.connectionResult))
	mux.HandleFunc("POST /api/agent/pair", h.pair)
	mux.HandleFunc("GET /api/agent/install.sh", h.installScript)
	mux.HandleFunc("GET /api/agent/downloads/{rest...}", h.downloads)
	mux.HandleFunc("GET /api/agent/channel-policy", h.requireNode(h.channelPolicy))
	mux.HandleFunc("GET /api/agent/channel", h.requireNode(h.channel))
	mux.HandleFunc("POST /api/agent/feedback", h.requireNode(h.feedback))
	mux.HandleFunc("GET /api/agent/state", h.requireNode(h.state))
	mux.HandleFunc("POST /api/agent/report", h.requireNode(h.report))
	mux.HandleFunc("POST /api/agent/removal", h.requireNode(h.nodeRemoval))
	mux.HandleFunc("POST /api/agent/beat", h.requireNode(h.beat))
	mux.HandleFunc("POST /api/agent/diagnostics", h.requireNode(h.diagnostics))
}

type ctxKey struct{}

func nodeFrom(r *http.Request) *domain.Node {
	n, _ := r.Context().Value(ctxKey{}).(*domain.Node)
	return n
}

func (h *handlers) requireNode(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if tok == "" {
			fail(w, http.StatusUnauthorized, "missing token")
			return
		}
		n, err := h.Store.NodeByTokenHash(r.Context(), auth.SHA256Hex(tok))
		if errors.Is(err, store.ErrNotFound) {
			fail(w, http.StatusUnauthorized, "unknown token")
			return
		}
		if err != nil {
			fail(w, http.StatusInternalServerError, "internal error")
			return
		}
		if r.Header.Get(agentproto.ChannelVersionHeader) == agentproto.ChannelVersion && r.URL.Path != "/api/agent/channel" {
			policy, policyErr := h.Store.AgentChannel(r.Context(), n.ID)
			if policyErr != nil {
				fail(w, 500, "internal error")
				return
			}
			w.Header().Set(agentproto.ChannelVersionHeader, agentproto.ChannelVersion)
			w.Header().Set(agentproto.ChannelModeHeader, policy.Mode)
			w.Header().Set(agentproto.ChannelRevisionHeader, strconv.FormatUint(policy.Revision, 10))
			active := "http"
			if r.Context().Value(channelContextKey{}) == true {
				active = "websocket"
			} else if r.Header.Get(agentproto.ChannelActiveHeader) == "pull" {
				active = "pull"
			}
			if err := h.Store.ObserveAgentChannel(r.Context(), n.ID, auth.SHA256Hex(tok), active, r.Header.Get(agentproto.ChannelReasonHeader)); err != nil {
				fail(w, 500, "internal error")
				return
			}
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, n)))
	}
}

func (h *handlers) pair(w http.ResponseWriter, r *http.Request) {
	var in agentproto.PairRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Code == "" {
		fail(w, http.StatusBadRequest, "code is required")
		return
	}
	ip := ratelimit.ClientIP(r)
	if h.Pairs != nil {
		if allowed, wait := h.Pairs.Allow(ip); !allowed {
			fail(w, http.StatusTooManyRequests, "too many pairing attempts; try again in "+wait.String())
			return
		}
	}
	h.Store.Topology.Lock()
	defer h.Store.Topology.Unlock()
	pending, lookupErr := h.Store.NodeByPairCode(r.Context(), strings.ToUpper(strings.TrimSpace(in.Code)))
	if lookupErr == nil && pending.ModeManaged && !in.NodeModes {
		fail(w, 409, "this node requires bosun with monitor-only mode support")
		return
	}
	token := auth.Token(32)
	n, err := h.Store.RedeemPairCode(r.Context(), strings.ToUpper(strings.TrimSpace(in.Code)), auth.SHA256Hex(token), in.Hostname, in.Version, in.Platform)
	if errors.Is(err, store.ErrNotFound) {
		if h.Pairs != nil {
			h.Pairs.Fail(ip)
		}
		fail(w, http.StatusNotFound, "invalid or expired pairing code")
		return
	}
	if err != nil {
		fail(w, http.StatusInternalServerError, "internal error")
		return
	}
	if n.PublicAddr == "" {
		// The agent's source address is the best guess for a node the
		// operator has not addressed yet; only a public unicast IP counts
		// (a node behind NAT or a proxy still needs the real one).
		if p := net.ParseIP(ip); p != nil && p.IsGlobalUnicast() && !p.IsPrivate() {
			if err := h.Store.FillPublicAddr(r.Context(), n.ID, ip); err == nil {
				n.PublicAddr = ip
			}
		}
	}
	h.Log.Info("node paired", "node", n.ID, "name", n.Name, "hostname", in.Hostname, "version", in.Version, "public_addr", n.PublicAddr)
	ok(w, agentproto.PairResponse{NodeID: strconv.FormatInt(n.ID, 10), Token: token})
}

// state returns the desired state; a matching If-None-Match yields 304.
// state returns the node's desired state. With ?wait=30s and a matching
// If-None-Match the request is held (re-checking every two seconds) until
// the revision changes or the window ends, so edits reach nodes almost at
// once without a persistent connection.
func (h *handlers) state(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set(agentproto.ConnectionVersionHeader, agentproto.ConnectionVersion)
	w.Header().Set("Vary", agentproto.ConfigSessionHeader+", "+agentproto.ConfigDeliveryHeader+", "+agentproto.DiagnosticsVersionHeader+", "+agentproto.DiagnosticsNonceHeader+", "+agentproto.DiagnosticsChallengeHeader+", "+agentproto.DiagnosticsCursorHeader+", "+agentproto.ConnectionVersionHeader+", "+agentproto.ConnectionCursorHeader+", "+agentproto.StandaloneAuthHeader+", "+agentproto.ConnectionProxyVersionHeader+", "+agentproto.ConnectionProbeVersionHeader+", "+agentproto.ConnectionProbeCursorHeader)
	n := nodeFrom(r)
	session := r.Header.Get(agentproto.ConfigSessionHeader)
	if session != "" && !validConfigSession(session) {
		fail(w, http.StatusBadRequest, "invalid configuration session")
		return
	}
	diagnostic := h.Diagnostics != nil && r.Header.Get(agentproto.DiagnosticsVersionHeader) == agentproto.DiagnosticsVersion
	if diagnostic && (!validConfigSession(session) || !service.DiagnosticsIDPattern.MatchString(r.Header.Get(agentproto.DiagnosticsNonceHeader))) {
		fail(w, 400, "invalid diagnostics session or nonce")
		return
	}
	wait, _ := time.ParseDuration(r.URL.Query().Get("wait"))
	if wait > 50*time.Second {
		wait = 50 * time.Second
	}
	deadline := time.Now().Add(wait)
	tokenHash := auth.SHA256Hex(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	observeConnection(h, r, n.ID, tokenHash)
	for {
		h.Store.Accounts.RLock()
		// A reset can reuse node IDs while this long poll is asleep. Resolve
		// the token again under the same lock as the state snapshot; never
		// let an old authenticated Node pointer read a new installation.
		fresh, err := h.Store.NodeByTokenHash(r.Context(), tokenHash)
		if err != nil {
			h.Store.Accounts.RUnlock()
			if errors.Is(err, store.ErrNotFound) {
				fail(w, http.StatusUnauthorized, "unknown token")
			} else {
				fail(w, http.StatusInternalServerError, "internal error")
			}
			return
		}
		n = fresh
		st, err := h.State.Cached(r.Context(), n, time.Now())
		var control *agentproto.DiagnosticsControl
		var diagnosticWake <-chan struct{}
		if diagnostic && err == nil {
			control, diagnosticWake = h.Diagnostics.Control(r.Context(), n.ID, tokenHash, session, r.Header.Get(agentproto.DiagnosticsNonceHeader), r.Header.Get(agentproto.DiagnosticsChallengeHeader), time.Now())
		}
		h.Store.Accounts.RUnlock()
		if err != nil {
			h.Log.Error("build state", "node", n.ID, "err", err)
			fail(w, http.StatusInternalServerError, "internal error")
			return
		}
		// Never deliver standalone credentials to an old/downgraded process:
		// persisted reports alone cannot identify the process making this pull.
		if r.Header.Get(agentproto.StandaloneAuthHeader) != agentproto.StandaloneAuthVersion {
			for _, ib := range st.Node.Inbounds {
				if ib.Standalone != nil {
					fail(w, 409, "upgrade bosun to use standalone inbounds")
					return
				}
			}
		}
		// Cached state is shared across concurrent requests. Delivery metadata is
		// private to this process session and must never mutate the cache.
		response := *st
		response.Diagnostics = control
		if r.Header.Get(agentproto.ConnectionProbeVersionHeader) == agentproto.ConnectionProbeVersion {
			response.ConnectionProbe, err = h.Store.AgentConnectionProbeControl(r.Context(), n.ID, tokenHash)
			if err != nil {
				fail(w, 500, "detection unavailable")
				return
			}
		}
		if r.Header.Get(agentproto.ConnectionVersionHeader) == agentproto.ConnectionVersion {
			response.ConnectionMigration, err = h.Store.AgentConnectionControl(r.Context(), n.ID, tokenHash, r.Header.Get(agentproto.ConnectionProxyVersionHeader) == agentproto.ConnectionProxyVersion)
			if err != nil {
				fail(w, 500, "internal error")
				return
			}
		}
		if session != "" && st.ConfigRevision != "" {
			response.ConfigDelivery, err = h.Store.PrepareNodeConfigDeliveryForLines(r.Context(), n.ID, tokenHash, session, st.ConfigRevision, st.Revision, st.Forwards, time.Now(), r.Header.Get(agentproto.ConfigDeliveryHeader))
			if err != nil {
				if errors.Is(err, store.ErrNotFound) {
					fail(w, http.StatusUnauthorized, "node identity changed")
				} else {
					fail(w, http.StatusInternalServerError, "internal error")
				}
				return
			}
		}
		deliveryID := ""
		if response.ConfigDelivery != nil {
			deliveryID = response.ConfigDelivery.ID
		}
		metadataChanged := session != "" && r.Header.Get(agentproto.ConfigDeliveryHeader) != deliveryID
		if response.ConnectionProbe != nil && r.Header.Get(agentproto.ConnectionProbeCursorHeader) != response.ConnectionProbe.ID {
			metadataChanged = true
		}
		if response.ConnectionMigration != nil && r.Header.Get(agentproto.ConnectionCursorHeader) != response.ConnectionMigration.ID {
			metadataChanged = true
		}
		if control != nil && r.Header.Get(agentproto.DiagnosticsCursorHeader) != control.Epoch+":"+strconv.FormatUint(control.Generation, 10) {
			metadataChanged = true
		}
		etag := `"` + st.Revision + `"`
		if metadataChanged || !strings.Contains(r.Header.Get("If-None-Match"), etag) {
			w.Header().Set("ETag", etag)
			ok(w, &response)
			return
		}
		if time.Now().After(deadline) {
			w.Header().Set("ETag", etag)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-diagnosticWake:
		case <-time.After(2 * time.Second):
		}
	}
}

func (h *handlers) report(w http.ResponseWriter, r *http.Request) {
	n := nodeFrom(r)
	var rep agentproto.Report
	if err := json.NewDecoder(r.Body).Decode(&rep); err != nil {
		fail(w, http.StatusBadRequest, "bad json")
		return
	}
	if rep.NodeMode.Validate() != nil {
		fail(w, 400, "invalid node mode")
		return
	}
	tokenHash := auth.SHA256Hex(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if err := h.Store.ReportNodeMode(r.Context(), n.ID, tokenHash, rep.NodeMode, rep.NodeModeRevision, rep.NodeModeError); err != nil {
		fail(w, 500, "internal error")
		return
	}
	if err := h.Store.ObserveNodeAddresses(r.Context(), n.ID, tokenHash, rep.PublicAddresses, time.Now()); err != nil {
		fail(w, 400, "invalid address observation or node identity")
		return
	}
	if rep.PublicAddresses != nil {
		h.Addresses.Notify(n.ID)
	}
	if err := h.Store.ObserveNodeHostname(r.Context(), n.ID, tokenHash, rep.Hostname); err != nil {
		h.Log.Error("save node hostname", "err", err)
		fail(w, 500, "internal error")
		return
	}
	metrics.NodeReports.Inc(nil)
	ctx := r.Context()
	now := time.Now()
	if err := h.Store.SetWireGuardReport(ctx, n.ID, tokenHash, rep.WireGuard); err != nil {
		h.Log.Error("save WireGuard report", "err", err)
		fail(w, 500, "internal error")
		return
	}
	if err := h.Store.SetCoreInventory(ctx, n.ID, rep.CoreInventory); err != nil {
		h.Log.Error("save core inventory", "err", err)
		fail(w, 500, "internal error")
		return
	}
	if rep.Doctor != nil {
		_ = h.Store.SetNodeDoctor(ctx, n.ID, rep.Doctor)
	}
	for _, jr := range rep.Jobs {
		if err := h.Store.CompleteReportedNodeJob(ctx, n.ID, jr.ID, jr.Result, jr.Error); err != nil {
			h.Log.Error("complete node job", "job", jr.ID, "err", err)
			fail(w, http.StatusInternalServerError, "internal error")
			return
		}
		if jr.Kind == "warp_register" && len(jr.Result) > 0 {
			_ = h.Store.SetNodeWARP(ctx, n.ID, jr.Result)
		}
	}
	// Traffic is attributed to the node's first inbound for daily stats; the
	// subscription charge is per user regardless of inbound.
	inbounds, err := h.Store.InboundsByNode(ctx, n.ID)
	if err != nil {
		h.Log.Error("node inbounds", "err", err)
		fail(w, 500, "internal error")
		return
	}
	var inboundID int64
	if len(inbounds) > 0 {
		inboundID = inbounds[0].ID
	}
	// A node may only account for users it actually serves: a compromised
	// box must not be able to drain other users' quotas or trip their
	// device limits.
	agentIDs, err := h.Store.NodeAgentUserIDs(ctx, n.ID)
	if err != nil {
		h.Log.Error("node users", "node", n.ID, "err", err)
		fail(w, 500, "internal error")
		return
	}
	allowed := map[int64]bool{}
	for _, id := range agentIDs {
		allowed[id] = true
	}
	// Agents from bosun v0.36 say which inbound each delta went through:
	// the daily bucket is exact and the charge goes to that inbound's
	// group. Older agents (or cores that cannot tell) fall back to the
	// node's groups as a whole.
	groups, err := h.Store.NodeGroups(ctx, n.ID)
	if err != nil {
		h.Log.Error("node groups", "err", err)
		fail(w, 500, "internal error")
		return
	}
	byTag := map[string]*domain.Inbound{}
	for _, ib := range inbounds {
		byTag[ib.Tag] = ib
	}
	accessGroups := make(map[int64][]int64)
	dropped := 0
	samples := make([]store.TrafficSample, 0, len(rep.Traffic))
	for _, t := range rep.Traffic {
		t.UserID = agentIDs[t.UserID]
		if !allowed[t.UserID] || t.Up < 0 || t.Down < 0 {
			dropped++
			continue
		}
		// A counter glitch (or a hostile node) must not be able to add an
		// absurd amount: past maxDelta the value is refused, not clamped,
		// because a wrong number in the database poisons every later read
		// of that column.
		if t.Up > maxTrafficDelta || t.Down > maxTrafficDelta {
			h.Log.Warn("traffic delta out of range, dropped", "node", n.ID, "user", t.UserID, "up", t.Up, "down", t.Down)
			dropped++
			continue
		}
		s := store.TrafficSample{UserID: t.UserID, InboundID: inboundID, Groups: groups, Up: t.Up, Down: t.Down, UnattributedInbound: true}
		if ib, ok := byTag[t.Inbound]; ok && t.Inbound != "" {
			s.InboundID, s.Groups = ib.ID, nil
			s.UnattributedInbound = false
			if groups, loaded := accessGroups[ib.ID]; loaded {
				s.Groups = groups
			} else {
				access, err := h.Store.InboundAccess(ctx, ib.ID)
				if err != nil {
					h.Log.Error("inbound access", "err", err)
					fail(w, 500, "internal error")
					return
				}
				s.Groups = access.GroupIDs
				accessGroups[ib.ID] = access.GroupIDs
			}
		}
		samples = append(samples, s)
	}
	// Receipt and all billing/statistic counters commit together. Retries
	// cannot consume a receipt after a failed write or recount node totals.
	inTotals := map[int64]spec.Traffic{}
	outTotals := map[string]spec.Traffic{}
	for tag, t := range rep.Inbounds {
		if ib, ok := byTag[tag]; ok && validTraffic(t) {
			inTotals[ib.ID] = t
		}
	}
	for tag, t := range rep.Outbounds {
		if len(tag) <= 255 && spec.Plain(tag) && validTraffic(t) {
			outTotals[tag] = t
		}
	}
	if !store.ValidTrafficReceipt(rep.TrafficEpoch, rep.TrafficSeq) {
		fail(w, 400, "invalid traffic receipt")
		return
	}
	first, seen, err := h.Store.AcceptNodeTraffic(ctx, n.ID, rep.TrafficEpoch, rep.TrafficSeq, samples, inTotals, outTotals, now, store.TrafficObservation{Sample: rep.TrafficSample, DiscardedSamples: dropped, TokenHash: tokenHash})
	if err != nil {
		h.Log.Error("accept traffic", "node", n.ID, "err", err)
		fail(w, http.StatusInternalServerError, "internal error")
		return
	}
	if seen {
		samples = nil
	}
	if h.Dyn != nil && len(samples) > 0 {
		h.Dyn.Observe(ctx, samples, rep.TrafficWindowSeconds, now)
	}
	for _, uid := range first {
		email := ""
		if u, err := h.Store.UserByID(ctx, uid); err == nil {
			email = u.Email
		}
		h.Log.Info("user first connected", "user", uid, "node", n.ID)
		h.Hooks.Emit(ctx, webhook.UserFirstConnected, map[string]any{"user_id": uid, "email": email, "node_id": n.ID, "node": n.Name})
	}
	if dropped > 0 {
		h.Log.Warn("traffic samples for users this node does not serve were dropped", "node", n.ID, "dropped", dropped)
	}
	for name, ips := range rep.Online {
		if u, err := h.Store.UserByUUID(ctx, name); err == nil && allowed[u.ID] {
			_ = h.Store.UpsertOnline(ctx, u.ID, n.ID, ips, now)
		}
	}
	h.ingestConnections(ctx, n, rep, inbounds, allowed, now)
	h.ingestAudits(ctx, n, rep, inbounds, allowed, now)
	for _, f := range rep.Forwards {
		_ = h.Store.UpsertForwardStatus(ctx, n.ID, f)
	}
	renewed, err := h.Store.RecordNodeReport(ctx, n.ID, tokenHash, rep, !seen, now)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			fail(w, http.StatusUnauthorized, "node identity changed")
		} else {
			h.Log.Error("record node report", "err", err)
			fail(w, http.StatusInternalServerError, "internal error")
		}
		return
	}
	if renewed && h.Probe != nil {
		h.Probe.Invalidate()
	}
	// The report just wrote traffic and client addresses: rebuild fresh
	// so device-limit changes show up in this very answer.
	h.State.Invalidate()
	st, err := h.State.Build(ctx, n, now)
	changed := err == nil && st.Revision != rep.Revision
	resp := agentproto.ReportResponse{StateChanged: changed}
	if n.UpgradeTo != "" && n.UpgradeTo != rep.Version {
		resp.UpgradeTo = n.UpgradeTo
	}
	ok(w, resp)
}

func ok(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// installScript serves the one-liner target Captain prints for a new node:
// a shell script that runs the bosun installer with this panel's address and
// the pairing code. It only exists while the code is redeemable, so the URL
// is as secret as the code itself.
func (h *handlers) installScript(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.URL.Query().Get("pair"))
	if code == "" {
		http.Error(w, "pair code required", http.StatusBadRequest)
		return
	}
	installNode, err := h.Store.NodeByPairCode(r.Context(), code)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if installNode == nil {
		http.Error(w, "pairing code unknown, expired or already used; issue a new one from the node page", http.StatusNotFound)
		return
	}
	upstream := h.BosunInstaller
	if upstream == "" {
		upstream = "https://raw.githubusercontent.com/zeptop-dev/bosun/master/scripts/install.sh"
	}
	modeArg := ""
	if installNode.Mode == spec.NodeMonitor {
		modeArg = " --monitor-only"
	}
	endpoint := agentendpoint.EffectiveURL(installNode.AgentURL, h.Store.DefaultAgentURL(r.Context(), h.AgentURL), h.BaseURL)
	headerArg := ""
	sourceArg := ""
	if installNode.DownloadSource == "captain" {
		upstream = endpoint + "/api/agent/downloads/bootstrap/install.sh"
		headerArg = " --max-redirs 0 --proto '=https' --proto-redir '=https' -H " + shellQuote("X-Bosun-Pair-Code: "+code)
		sourceArg = " --download-source captain"
	}
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprintf(w, `#!/bin/sh
# Generated by Captain: installs bosun on this server and pairs it with the panel.
set -eu
[ "$(id -u)" = 0 ] || { echo "run as root" >&2; exit 1; }
command -v curl >/dev/null || { echo "curl is required" >&2; exit 1; }
installer=$(mktemp)
trap 'rm -f "$installer"' EXIT HUP INT TERM
curl -q -fsSL --globoff%s %s -o "$installer"
for arg in "$@"; do
  if [ "$arg" = --system-packages ] && ! grep -Fqx '# bosun-installer-feature: system-packages-v1' "$installer"; then
    echo 'The downloaded installer does not support the selected system-package option. Update Captain or the bosun installer, then retry.' >&2
    exit 2
  fi
done
sh "$installer" --captain %s --pair %s%s%s "$@"
`, headerArg, shellQuote(upstream), shellQuote(endpoint), shellQuote(code), modeArg, sourceArg)
}

// Go quoted strings are not shell quoting: dollar substitutions inside double
// quotes would still execute. All generated arguments are literal shell words.
func shellQuote(v string) string { return "'" + strings.ReplaceAll(v, "'", "'\"'\"'") + "'" }

// beat stores one frequent host sample while probing is enabled.
func (h *handlers) beat(w http.ResponseWriter, r *http.Request) {
	var b agentproto.Beat
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		fail(w, http.StatusBadRequest, "bad json")
		return
	}
	if h.Probe != nil {
		tokenHash := auth.SHA256Hex(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if err := h.Probe.Record(r.Context(), nodeFrom(r), b.Version, b.Host, time.Now(), tokenHash); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				fail(w, http.StatusUnauthorized, "node identity changed")
				return
			}
			h.Log.Error("record beat", "node", nodeFrom(r).ID, "err", err)
			// Success acknowledges the node's pending measurement batch. A failed
			// transaction must remain retryable, including its sample cursors.
			fail(w, http.StatusInternalServerError, "internal error")
			return
		}
	}
	if h.State != nil {
		h.State.Invalidate()
	}
	w.WriteHeader(http.StatusNoContent)
}

// ingestConnections stores the report's connection log rows when the
// setting is on (a node that still logs after it was switched off is
// ignored). Users are resolved by UUID, inbounds by tag; unknown users
// and users the node does not serve are dropped.
func (h *handlers) ingestConnections(ctx context.Context, n *domain.Node, rep agentproto.Report, inbounds []*domain.Inbound, allowed map[int64]bool, now time.Time) {
	if len(rep.Connections) == 0 && rep.ConnDropped == 0 {
		return
	}
	var cl store.ConnLogSettings
	_ = h.Store.GetSetting(ctx, store.SettingConnLog, &cl)
	if !cl.Enabled {
		return
	}
	tagID := map[string]int64{}
	for _, ib := range inbounds {
		tagID[ib.Tag] = ib.ID
	}
	users := map[string]int64{}
	rows := make([]store.ConnRow, 0, len(rep.Connections))
	for _, ev := range rep.Connections {
		uid, seen := users[ev.User]
		if !seen {
			if u, err := h.Store.UserByUUID(ctx, ev.User); err == nil && allowed[u.ID] {
				uid = u.ID
			}
			users[ev.User] = uid
		}
		if uid == 0 || ev.Host == "" {
			continue
		}
		rows = append(rows, store.ConnRow{UserID: uid, NodeID: n.ID, InboundID: tagID[ev.Inbound], At: eventTime(ev.At, now), ClientIP: ev.ClientIP, Host: ev.Host, Port: ev.Port, Network: ev.Network})
	}
	if err := h.Store.AddConnEvents(ctx, rows); err != nil {
		h.Log.Error("connection log", "node", n.ID, "rows", len(rows), "err", err)
	}
	if rep.ConnDropped > 0 {
		h.Log.Warn("node dropped connection log events (buffer full)", "node", n.ID, "dropped", rep.ConnDropped)
	}
}

// ingestAudits stores audit-rule hits, tells the webhooks, and applies the
// auto-ban when a user crossed the configured number of hits in the window.
func (h *handlers) ingestAudits(ctx context.Context, n *domain.Node, rep agentproto.Report, inbounds []*domain.Inbound, allowed map[int64]bool, now time.Time) {
	if len(rep.Audits) == 0 && rep.AuditDropped == 0 {
		return
	}
	var as store.AuditSettings
	if err := h.Store.GetSetting(ctx, store.SettingAudit, &as); err != nil {
		h.Log.Error("audit settings", "node", n.ID, "err", err)
		return
	}
	// The node only reports hits for rules the panel gave it: a rule id it
	// invented, or an action that does not match the rule, is dropped.
	rules, err := h.Store.AuditRules(ctx, false)
	if err != nil {
		h.Log.Error("audit rules", "node", n.ID, "err", err)
		return
	}
	byID := make(map[int64]store.AuditRule, len(rules))
	for _, r := range rules {
		byID[r.ID] = r
	}
	tagID := map[string]int64{}
	for _, ib := range inbounds {
		tagID[ib.Tag] = ib.ID
	}
	users := map[string]*domain.User{}
	rows := make([]store.AuditHit, 0, len(rep.Audits))
	blocks := map[int64]bool{} // users whose hits can count toward a ban
	var lines []string
	for _, ev := range rep.Audits {
		rule, known := byID[ev.RuleID]
		if !known || rule.Action != ev.Action {
			h.Log.Warn("audit hit for an unknown rule or a changed action, dropped", "node", n.ID, "rule", ev.RuleID, "action", ev.Action)
			continue
		}
		u, seen := users[ev.User]
		if !seen {
			if x, err := h.Store.UserByUUID(ctx, ev.User); err == nil && allowed[x.ID] {
				u = x
			}
			users[ev.User] = u
		}
		if u == nil || ev.Host == "" {
			continue
		}
		rows = append(rows, store.AuditHit{UserID: u.ID, NodeID: n.ID, InboundID: tagID[ev.Inbound], RuleID: ev.RuleID, At: eventTime(ev.At, now), ClientIP: ev.ClientIP, Host: ev.Host, Port: ev.Port, Action: ev.Action})
		if ev.Action == "block" {
			blocks[u.ID] = true
		}
		h.Hooks.Emit(ctx, webhook.UserAuditHit, map[string]any{"user_id": u.ID, "email": u.Email, "node_id": n.ID, "node": n.Name, "rule_id": ev.RuleID, "rule": ev.RuleName, "action": ev.Action, "host": ev.Host, "port": ev.Port, "client_ip": ev.ClientIP})
		if as.NotifyAdmin {
			// The host and the rule name come from the node: escape them.
			lines = append(lines, fmt.Sprintf("%s → %s:%d (%s, %s)", notify.Escape(u.Email), notify.Escape(ev.Host), ev.Port, notify.Escape(rule.Name), ev.Action))
		}
	}
	if err := h.Store.AddAuditHits(ctx, rows); err != nil {
		h.Log.Error("audit log", "node", n.ID, "rows", len(rows), "err", err)
		return
	}
	if rep.AuditDropped > 0 {
		h.Log.Warn("node dropped audit hits (buffer full)", "node", n.ID, "dropped", rep.AuditDropped)
	}
	if len(lines) > 0 && h.Notify != nil {
		if len(lines) > 10 {
			lines = append(lines[:10], fmt.Sprintf("… and %d more", len(lines)-10))
		}
		h.Notify.AdminAsync("🔍 Audit hits on " + notify.Escape(n.Name) + "\n" + strings.Join(lines, "\n"))
	}
	if as.AutoBanHits <= 0 {
		return
	}
	for _, u := range users {
		if u == nil || u.Status != "active" || u.IsStaff() || !blocks[u.ID] {
			continue
		}
		cnt, err := h.Store.CountBlockedAuditHits(ctx, u.ID, time.Now().Add(-as.Window()))
		if err != nil || cnt < as.AutoBanHits {
			continue
		}
		if err := h.Store.UpdateUser(ctx, u.ID, "banned", u.GroupID, ""); err != nil {
			h.Log.Error("audit auto-ban", "user", u.ID, "err", err)
			continue
		}
		_ = h.Store.DeleteUserSessions(ctx, u.ID)
		if h.State != nil {
			h.State.Invalidate()
		}
		h.Log.Warn("user banned by audit rules", "user", u.ID, "hits", cnt, "window", as.Window())
		h.Hooks.Emit(ctx, webhook.UserAuditBanned, map[string]any{"user_id": u.ID, "email": u.Email, "hits": cnt, "window_hours": int(as.Window().Hours())})
		if h.Notify != nil {
			h.Notify.AdminAsync(fmt.Sprintf("⛔ %s banned: %d audit hits within %dh", notify.Escape(u.Email), cnt, int(as.Window().Hours())))
		}
	}
}

// maxTrafficDelta is the largest per-user delta one report may carry
// (1 PiB): more than any real interval and far from overflowing the
// database column when it accumulates.
const maxTrafficDelta = int64(1) << 50

// eventTime keeps a node's timestamp inside a plausible range: a clock
// that is wrong (or a node that lies) must not file rows in the future,
// where retention would never reach them, or far in the past.
func eventTime(unix int64, now time.Time) time.Time {
	t := time.Unix(unix, 0)
	if unix <= 0 || t.After(now.Add(5*time.Minute)) || t.Before(now.Add(-48*time.Hour)) {
		return now
	}
	return t
}

func validTraffic(t spec.Traffic) bool {
	return t.Up >= 0 && t.Down >= 0 && t.Up <= maxTrafficDelta && t.Down <= maxTrafficDelta
}

// A process session is a random, bounded identifier, never a node credential.
func validConfigSession(session string) bool {
	if len(session) != 32 {
		return false
	}
	for _, c := range session {
		if !(c >= '0' && c <= '9') && !(c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
