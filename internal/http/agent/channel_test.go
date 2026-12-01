package agent

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zeptop-dev/bosun/pkg/agentproto"
	"github.com/zeptop-dev/captain/internal/auth"
	"github.com/zeptop-dev/captain/internal/domain"
	"github.com/zeptop-dev/captain/internal/store"
	"github.com/zeptop-dev/captain/internal/testdb"
	"golang.org/x/net/websocket"
)

func TestChannelWorkerPanicIsIsolated(t *testing.T) {
	st := store.New(testdb.Open(t))
	node := &domain.Node{Name: "Channel recovery fixture"}
	if err := st.CreateNode(context.Background(), node, "RECOVERY", time.Hour); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE nodes SET token_hash=? WHERE id=?`, auth.SHA256Hex("fixture-token"), node.ID); err != nil {
		t.Fatal(err)
	}
	// Missing State deliberately panics inside a background worker. This must
	// close only that connection, not terminate the application process.
	h := &handlers{Deps: Deps{Store: st, Log: slog.Default()}}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/agent/channel", h.requireNode(h.channel))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	config, err := websocket.NewConfig("ws"+strings.TrimPrefix(srv.URL, "http")+"/api/agent/channel", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	config.Header.Set(agentproto.ChannelVersionHeader, "1")
	config.Header.Set("Authorization", "Bearer fixture-token")
	conn, err := config.DialContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	if err = websocket.JSON.Send(conn, agentproto.ChannelFrame{ID: 1, Method: "GET", Path: "/api/agent/state"}); err != nil {
		t.Fatal(err)
	}
	var out agentproto.ChannelFrame
	if err = websocket.JSON.Receive(conn, &out); err == nil {
		t.Fatal("expected the failed operation to close its connection", out)
	}
	if _, err = st.NodeByID(context.Background(), node.ID); err != nil {
		t.Fatal("store unavailable after isolated panic", err)
	}
}

func TestIdleChannelHonorsListenerCancellation(t *testing.T) {
	st := store.New(testdb.Open(t))
	node := &domain.Node{Name: "Channel cancellation fixture"}
	if err := st.CreateNode(context.Background(), node, "CANCEL", time.Hour); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE nodes SET token_hash=? WHERE id=?`, auth.SHA256Hex("fixture-token"), node.ID); err != nil {
		t.Fatal(err)
	}
	h := &handlers{Deps: Deps{Store: st, Log: slog.Default()}}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/agent/channel", h.requireNode(h.channel))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := httptest.NewUnstartedServer(mux)
	srv.Config.BaseContext = func(net.Listener) context.Context { return ctx }
	srv.Start()
	defer srv.Close()
	config, err := websocket.NewConfig("ws"+strings.TrimPrefix(srv.URL, "http")+"/api/agent/channel", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	config.Header.Set(agentproto.ChannelVersionHeader, "1")
	config.Header.Set("Authorization", "Bearer fixture-token")
	conn, err := config.DialContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	cancel()
	conn.SetDeadline(time.Now().Add(time.Second))
	var out agentproto.ChannelFrame
	if err = websocket.JSON.Receive(conn, &out); err == nil {
		t.Fatal("idle socket survived cancellation")
	}
}
