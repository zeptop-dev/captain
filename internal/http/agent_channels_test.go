package http

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/zeptop-dev/bosun/pkg/agentproto"
	"github.com/zeptop-dev/captain/internal/store"
	"golang.org/x/net/websocket"
)

func openAgentChannel(t *testing.T, r *rig) *websocket.Conn {
	t.Helper()
	cfg, err := websocket.NewConfig("ws"+strings.TrimPrefix(r.srv.URL, "http")+"/api/agent/channel", r.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Header.Set("Authorization", "Bearer "+r.agent.token)
	cfg.Header.Set(agentproto.ChannelVersionHeader, agentproto.ChannelVersion)
	conn, err := cfg.DialContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}
func channelRoundTrip(t *testing.T, c *websocket.Conn, f agentproto.ChannelFrame) agentproto.ChannelFrame {
	t.Helper()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if err := websocket.JSON.Send(c, f); err != nil {
		t.Fatal(err)
	}
	var out agentproto.ChannelFrame
	if err := websocket.JSON.Receive(c, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
func TestAgentChannelPolicyAndLegacyCompatibility(t *testing.T) {
	r := newRig(t)
	path := "/api/admin/nodes/" + itoa(r.nodeID) + "/agent-transport"
	accessAuditCall(t, r.c, "PUT", path, map[string]string{"mode": "pull"}, 200)
	policyStatus, policyBody, policyHeaders := r.agent.do("GET", "/api/agent/channel-policy", nil, nil)
	if policyStatus != 204 || len(policyBody) != 0 || policyHeaders.Get(agentproto.ChannelModeHeader) != "pull" || policyHeaders.Get(agentproto.ChannelRevisionHeader) != "1" {
		t.Fatal("invalid recovery policy", policyStatus, policyHeaders)
	}

	code, _, h := r.agent.do("GET", "/api/agent/state", nil, map[string]string{agentproto.ChannelVersionHeader: agentproto.ChannelVersion, agentproto.ChannelActiveHeader: "http"})
	if code != 200 || h.Get(agentproto.ChannelModeHeader) != "pull" {
		t.Fatal(code, h)
	}
	view := mustJSON[store.AgentChannel](t, accessAuditCall(t, r.c, "GET", path, nil, 200))
	if view.Mode != "pull" || view.Active != "http" || view.ObservedAt == 0 {
		t.Fatal(view)
	}
	accessAuditCall(t, r.c, "PUT", path, map[string]string{"mode": "invalid"}, 400)
	if code, _, _ := r.agent.do("GET", "/api/agent/state", nil, nil); code != 200 {
		t.Fatal("legacy agent changed", code)
	}
	anonymous := &client{t: t, srv: r.srv}
	accessAuditCall(t, anonymous, "GET", path, nil, 401)
	// A new pairing identity must never inherit previous channel observations.
	accessAuditCall(t, r.c, "POST", "/api/admin/nodes/"+itoa(r.nodeID)+"/repair", nil, 200)
	view = mustJSON[store.AgentChannel](t, accessAuditCall(t, r.c, "GET", path, nil, 200))
	if view.Active != "" || view.ObservedAt != 0 {
		t.Fatal(view)
	}
}
func TestAgentExecutionFeedbackDoesNotTouchAccounting(t *testing.T) {
	r := newRig(t)
	session := strings.Repeat("a", 32)
	_, raw, _ := r.agent.do("GET", "/api/agent/state", nil, map[string]string{agentproto.ConfigSessionHeader: session})
	st := mustJSON[agentproto.State](t, raw)
	receipt := &agentproto.ConfigReceipt{Session: session, DeliveryID: st.ConfigDelivery.ID, ConfigRevision: st.ConfigRevision, StateRevision: st.Revision, Sequence: 1, ObservedAt: time.Now(), Applied: true}
	// The candidate must be echoed before an execution receipt can activate it.
	r.agent.do("GET", "/api/agent/state", nil, map[string]string{agentproto.ConfigSessionHeader: session, agentproto.ConfigDeliveryHeader: st.ConfigDelivery.ID})
	var before int
	r.st.DB().QueryRow(`SELECT count(*) FROM node_traffic_receipts`).Scan(&before)
	accessAuditCall(t, r.agent, "POST", "/api/agent/feedback", agentproto.Feedback{ConfigReceipt: receipt, AppliedRevision: st.Revision}, 204)
	got := mustJSON[configurationView](t, accessAuditCall(t, r.c, "GET", "/api/admin/nodes/"+itoa(r.nodeID)+"/configuration", nil, 200))
	if got.Status != "applied" {
		t.Fatal(got)
	}
	var after int
	r.st.DB().QueryRow(`SELECT count(*) FROM node_traffic_receipts`).Scan(&after)
	if after != before {
		t.Fatal("feedback changed accounting")
	}
	accessAuditCall(t, r.agent, "POST", "/api/agent/feedback", map[string]any{"traffic": []any{}}, 400)
	receipt.Sequence++
	receipt.Applied = false
	receipt.ObservedAt = time.Now()
	accessAuditCall(t, r.agent, "POST", "/api/agent/feedback", agentproto.Feedback{ConfigReceipt: receipt, AppliedRevision: st.Revision}, 204)
	got = mustJSON[configurationView](t, accessAuditCall(t, r.c, "GET", "/api/admin/nodes/"+itoa(r.nodeID)+"/configuration", nil, 200))
	if got.Status != "pending" {
		t.Fatal(got)
	}
}
func TestAgentChannelWebSocketIsolationAndRevocation(t *testing.T) {
	r := newRig(t)
	conn := openAgentChannel(t, r)
	out := channelRoundTrip(t, conn, agentproto.ChannelFrame{ID: 1, Method: "GET", Path: "/api/agent/state"})
	if out.Status != 200 {
		t.Fatal(out)
	}
	var st agentproto.State
	if json.Unmarshal(out.Body, &st) != nil || st.Revision == "" {
		t.Fatal("invalid state")
	}
	for i, path := range []string{"/api/admin/nodes", "https://evil.example.com/api/agent/state", "/api/agent/state?node_id=2", "/api/agent/pair"} {
		out = channelRoundTrip(t, conn, agentproto.ChannelFrame{ID: uint64(i + 2), Method: "GET", Path: path})
		if out.Status != 400 {
			t.Fatal(path, out.Status)
		}
	}
	if _, err := r.st.DB().Exec(`UPDATE nodes SET token_hash=NULL WHERE id=?`, r.nodeID); err != nil {
		t.Fatal(err)
	}
	out = channelRoundTrip(t, conn, agentproto.ChannelFrame{ID: 7, Method: http.MethodGet, Path: "/api/agent/state"})
	if out.Status != 401 {
		t.Fatal("revoked socket retained access", out.Status)
	}
}
