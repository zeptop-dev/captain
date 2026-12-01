package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zeptop-dev/bosun/pkg/agentproto"
	"github.com/zeptop-dev/captain/internal/auth"
	"golang.org/x/net/websocket"
)

type channelContextKey struct{}

// Long-lived connections never retain the Accounts lock. Every enclosed request
// reauthenticates the original token under the normal operation's lock lifetime.
func (h *handlers) channel(w http.ResponseWriter, r *http.Request) {
	// Authentication is exclusively the explicit node Bearer header, never
	// browser cookies or query parameters. Origin is not an identity proof.
	if r.Header.Get(agentproto.ChannelVersionHeader) != agentproto.ChannelVersion {
		fail(w, 400, "unsupported channel")
		return
	}
	originalID := nodeFrom(r).ID
	wsServer := websocket.Server{Handshake: func(_ *websocket.Config, _ *http.Request) error { return nil }, Handler: func(conn *websocket.Conn) {
		defer conn.Close()
		key := r.Header.Get("Authorization")
		if previous, loaded := h.channels.Swap(key, conn); loaded {
			_ = previous.(*websocket.Conn).Close()
		}
		defer h.channels.CompareAndDelete(key, conn)
		conn.MaxPayloadBytes = (16 << 20) + (64 << 10)
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		// Hijacked WebSockets are not closed by http.Server.Shutdown. Honor
		// the listener admission gate's cancellation even while no frame arrives.
		go func() { <-ctx.Done(); _ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second)); _ = conn.Close() }()
		var writes sync.Mutex
		var workers sync.WaitGroup
		defer func() { cancel(); workers.Wait() }()
		slots := make(chan struct{}, 8)
		for {
			_ = conn.SetReadDeadline(time.Now().Add(65 * time.Second))
			var frame agentproto.ChannelFrame
			if websocket.JSON.Receive(conn, &frame) != nil {
				return
			}
			if frame.ID == 0 {
				return
			}
			select {
			case slots <- struct{}{}:
			default:
				return
			}
			workers.Add(1)
			go func(f agentproto.ChannelFrame) {
				defer workers.Done()
				// HTTP's outer recovery cannot catch a panic in this worker.
				defer func() {
					if recover() != nil {
						if h.Log != nil {
							h.Log.Error("agent channel operation panic", "node", originalID)
						}
						cancel()
						_ = conn.Close()
					}
				}()
				defer func() { <-slots }()
				out := agentproto.ChannelFrame{ID: f.ID, Status: 400, Body: json.RawMessage(`{"error":"invalid channel operation"}`)}
				u, err := url.ParseRequestURI(f.Path)
				if err == nil && len(f.Body) <= 16<<20 && channelOperation(f.Method, u) {
					req := r.Clone(context.WithValue(ctx, channelContextKey{}, true))
					req.Method = f.Method
					req.URL = u
					req.RequestURI = f.Path
					req.Header = make(http.Header)
					req.Header.Set("Authorization", r.Header.Get("Authorization"))
					for k, v := range f.Headers {
						if channelHeader(k) {
							req.Header.Set(k, v)
						}
					}
					req.Header.Set(agentproto.ChannelVersionHeader, agentproto.ChannelVersion)
					req.Header.Set(agentproto.ChannelActiveHeader, "websocket")
					req.Body = io.NopCloser(bytes.NewReader(f.Body))
					req.ContentLength = int64(len(f.Body))
					result := &channelWriter{header: make(http.Header)}
					run := func(w http.ResponseWriter, q *http.Request) {
						if nodeFrom(q).ID != originalID {
							fail(w, 401, "unknown token")
							return
						}
						switch u.Path {
						case "/api/agent/state":
							h.state(w, q)
						case "/api/agent/report":
							h.report(w, q)
						case "/api/agent/beat":
							h.beat(w, q)
						case "/api/agent/feedback":
							h.feedback(w, q)
						}
					}
					func() {
						if u.Path != "/api/agent/state" {
							h.Store.Accounts.RLock()
							defer h.Store.Accounts.RUnlock()
						}
						h.requireNode(run)(result, req)
					}()
					out.Status = result.status
					if out.Status == 0 {
						out.Status = 200
					}
					out.Body = result.body.Bytes()
					out.Headers = map[string]string{}
					for k, vs := range result.header {
						if len(vs) > 0 {
							out.Headers[k] = vs[0]
						}
					}
				}
				writes.Lock()
				defer writes.Unlock()
				_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if websocket.JSON.Send(conn, out) != nil {
					cancel()
					_ = conn.Close()
				}
			}(frame)
		}
	}}
	wsServer.ServeHTTP(w, r)
}
func channelHeader(k string) bool {
	s := strings.ToLower(k)
	return s == "content-type" || s == "if-none-match" || strings.HasPrefix(s, "x-bosun-")
}
func channelOperation(method string, u *url.URL) bool {
	if u.IsAbs() || u.Host != "" || u.Fragment != "" {
		return false
	}
	if method == "GET" && u.Path == "/api/agent/state" {
		for k := range u.Query() {
			if k != "wait" {
				return false
			}
		}
		return true
	}
	return method == "POST" && u.RawQuery == "" && (u.Path == "/api/agent/report" || u.Path == "/api/agent/beat" || u.Path == "/api/agent/feedback")
}

type channelWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (w *channelWriter) Header() http.Header { return w.header }
func (w *channelWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}
func (w *channelWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = 200
	}
	if w.body.Len()+len(p) > agentproto.ChannelMaxBytes {
		return 0, io.ErrShortBuffer
	}
	return w.body.Write(p)
}
func (h *handlers) feedback(w http.ResponseWriter, r *http.Request) {
	var in agentproto.Feedback
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&in); err != nil {
		fail(w, 400, "invalid feedback")
		return
	}
	if err := h.Store.RecordAgentFeedback(r.Context(), nodeFrom(r).ID, auth.SHA256Hex(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")), in); err != nil {
		fail(w, 500, "internal error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Policy recovery never delivers state, credentials, commands or usage. A strict
// channel can be repaired from the console even when its own network is broken.
func (h *handlers) channelPolicy(w http.ResponseWriter, r *http.Request) {
	policy, err := h.Store.AgentChannel(r.Context(), nodeFrom(r).ID)
	if err != nil {
		fail(w, 500, "internal error")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set(agentproto.ChannelVersionHeader, agentproto.ChannelVersion)
	w.Header().Set(agentproto.ChannelModeHeader, policy.Mode)
	w.Header().Set(agentproto.ChannelRevisionHeader, strconv.FormatUint(policy.Revision, 10))
	w.WriteHeader(http.StatusNoContent)
}
