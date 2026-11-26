package channel

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"github.com/XiBeiChuiWang/cclow/internal/testutil"
	"github.com/gorilla/websocket"
	larkws "github.com/larksuite/oapi-sdk-go/v3/ws"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type wsGateway struct {
	server   *httptest.Server
	accepted chan *websocket.Conn
	ack      chan larkws.Frame
	mu       sync.Mutex
	conns    []*websocket.Conn
	count    atomic.Int64
	apps     sync.Map
}

func socketGateway(t *testing.T) *wsGateway {
	t.Helper()
	g := &wsGateway{accepted: make(chan *websocket.Conn, 64), ack: make(chan larkws.Frame, 256)}
	upgrader := websocket.Upgrader{}
	g.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/callback/ws/endpoint":
			var request larkws.BootstrapRequest
			if e := json.NewDecoder(r.Body).Decode(&request); e != nil {
				t.Error(e)
				w.WriteHeader(400)
				return
			}
			json.NewEncoder(w).Encode(larkws.EndpointResp{Code: 0, Data: &larkws.Endpoint{Url: "ws" + strings.TrimPrefix(g.server.URL, "http") + "/socket?device_id=device&service_id=1&app_id=" + request.AppID, ClientConfig: &larkws.ClientConfig{ReconnectCount: -1, ReconnectInterval: 0, ReconnectNonce: 0, PingInterval: 3600}}})
		case "/open-apis/auth/v3/tenant_access_token/internal":
			fmt.Fprint(w, `{"code":0,"tenant_access_token":"fixture-tenant-token","expire":7200}`)
		case "/open-apis/bot/v3/info":
			if r.Header.Get("Authorization") != "Bearer fixture-tenant-token" {
				t.Error("bot discovery must use tenant token")
			}
			fmt.Fprint(w, `{"code":0,"bot":{"open_id":"bot-discovered"}}`)
		case "/socket":
			c, e := upgrader.Upgrade(w, r, nil)
			if e != nil {
				return
			}
			g.mu.Lock()
			g.conns = append(g.conns, c)
			g.mu.Unlock()
			g.count.Add(1)
			g.apps.Store(c, r.URL.Query().Get("app_id"))
			g.accepted <- c
			for {
				_, raw, e := c.ReadMessage()
				if e != nil {
					return
				}
				var frame larkws.Frame
				if frame.Unmarshal(raw) != nil {
					continue
				}
				if frame.Method == int32(larkws.FrameTypeData) {
					g.ack <- frame
				}
			}
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(func() {
		g.mu.Lock()
		for _, c := range g.conns {
			c.Close()
		}
		g.mu.Unlock()
		g.server.Close()
	})
	return g
}
func (g *wsGateway) connection(t *testing.T) *websocket.Conn {
	t.Helper()
	select {
	case c := <-g.accepted:
		return c
	case <-time.After(5 * time.Second):
		t.Fatal("socket did not connect")
		return nil
	}
}
func (g *wsGateway) write(t *testing.T, c *websocket.Conn, eventID, messageID string) {
	t.Helper()
	appID, _ := g.apps.Load(c)
	raw := []byte(fmt.Sprintf(`{"schema":"2.0","header":{"event_id":%q,"event_type":"im.message.receive_v1","app_id":%q},"event":{"sender":{"sender_type":"user","sender_id":{"open_id":"person"}},"message":{"message_id":%q,"chat_id":"chat","chat_type":"group","message_type":"text","mentions":[{"key":"@_user_1","id":{"open_id":"bot-discovered"}}],"content":"{\"text\":\"@_user_1 hello\"}"}}}`, eventID, appID, messageID))
	frame := larkws.Frame{SeqID: 1, Method: int32(larkws.FrameTypeData), Service: 1, Headers: []larkws.Header{{Key: "type", Value: "event"}, {Key: "message_id", Value: eventID}, {Key: "sum", Value: "1"}, {Key: "seq", Value: "0"}}, Payload: raw}
	b, e := frame.Marshal()
	if e != nil {
		t.Fatal(e)
	}
	if e = c.WriteMessage(websocket.BinaryMessage, b); e != nil {
		t.Fatal(e)
	}
}
func (g *wsGateway) send(t *testing.T, c *websocket.Conn, eventID, messageID string) {
	t.Helper()
	started := time.Now()
	g.write(t, c, eventID, messageID)
	select {
	case ack := <-g.ack:
		var response larkws.Response
		if e := json.Unmarshal(ack.Payload, &response); e != nil || response.StatusCode != 200 {
			t.Fatal(string(ack.Payload), e)
		}
		if time.Since(started) > 3*time.Second {
			t.Fatal("event ack waited for business work")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no durable queue ack")
	}
}
func socketConfig(t *testing.T, base string) *config.Config {
	t.Helper()
	raw := []byte(fmt.Sprintf(`{"database":{"dsn_env":"DB"},"access_keys":[{"tenant_id":"a","subject_id":"app","key_env":"APP"}],"tenants":[{"id":"a","models":[{"id":"model","endpoint":"http://127.0.0.1:1","model_id":"model","api_key_env":"MODEL"}],"agents":[{"id":"agent","model_profile_id":"model"}],"bindings":[{"id":"bot","kind":"feishu","agent_id":"agent","feishu":{"mode":"websocket","app_id":"fixture-app","app_secret_env":"SOCKET_SECRET","group_policy":"mentions","api_base":%q}}]}]}`, base))
	cfg, e := config.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	return cfg
}
func TestFeishuConnectionsProtocolDedupReconnectLiveDisableAndShutdown(t *testing.T) {
	t.Setenv("SOCKET_SECRET", "fixture-secret")
	g := socketGateway(t)
	cfg := socketConfig(t, g.server.URL)
	var current atomic.Pointer[config.Config]
	current.Store(cfg)
	live := *cfg
	live.Source = func() (*config.Config, error) { return current.Load(), nil }
	store, e := storemysql.Open(t.Context(), testutil.MySQLDSN(t))
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	if e = store.Migrate(t.Context()); e != nil {
		t.Fatal(e)
	}
	m := NewFeishuConnections(store, &live, nil, FeishuConnectionOptions{PollInterval: 20 * time.Millisecond})
	other := NewFeishuConnections(store, &live, nil, FeishuConnectionOptions{PollInterval: 20 * time.Millisecond})
	m.Start(t.Context())
	other.Start(t.Context())
	defer m.Close(context.Background())
	defer other.Close(context.Background())
	conn := g.connection(t)
	g.send(t, conn, "event-1", "message-1")
	g.send(t, conn, "event-2", "message-1")
	runs, e := store.ListRuns(t.Context(), "a", core.ListOptions{})
	if e != nil || len(runs.Items) != 1 || runs.Items[0].Status != "queued" || runs.Items[0].CredentialContext != "group" {
		t.Fatal(runs, e)
	}
	if g.count.Load() != 1 {
		t.Fatal("multiple active socket owners", g.count.Load())
	}
	conn.Close()
	conn = g.connection(t)
	g.send(t, conn, "event-3", "message-1")
	runs, e = store.ListRuns(t.Context(), "a", core.ListOptions{})
	if e != nil || len(runs.Items) != 1 {
		t.Fatal(runs, e)
	}
	// Editing configuration restarts the live socket.
	changed := socketConfig(t, g.server.URL)
	changed.Tenants[0].Bindings[0].Feishu.GroupPolicy = "all"
	current.Store(changed)
	conn = g.connection(t)
	g.send(t, conn, "event-4", "message-2")
	t.Setenv("SOCKET_SECRET", "fixture-secret-rotated")
	conn = g.connection(t)
	g.send(t, conn, "event-5", "message-2")
	disabled := socketConfig(t, g.server.URL)
	disabled.Tenants[0].Bindings[0].Disabled = true
	current.Store(disabled)
	deadline := time.Now().Add(5 * time.Second)
	for {
		state, e := store.FeishuConnectionStatus(t.Context(), "a", "bot")
		if e == nil && state.Status == "disabled" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(state, e)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if e = m.Close(t.Context()); e != nil {
		t.Fatal(e)
	}
	if e = other.Close(t.Context()); e != nil {
		t.Fatal(e)
	}
	// Closing while actively connected joins the SDK and releases its durable lease.
	current.Store(socketConfig(t, g.server.URL))
	shutdown := NewFeishuConnections(store, &live, nil, FeishuConnectionOptions{PollInterval: 20 * time.Millisecond})
	shutdown.Start(t.Context())
	g.connection(t)
	shutdownCtx, shutdownCancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer shutdownCancel()
	if e = shutdown.Close(shutdownCtx); e != nil {
		t.Fatal("active socket shutdown failed", e)
	}
	after, e := store.AcquireFeishuConnection(t.Context(), "a", "bot", "fixture-app", "after-shutdown", time.Minute)
	if e != nil || after == nil {
		t.Fatal("shutdown did not release lease", e)
	}
	if e = store.ReleaseFeishuConnection(t.Context(), *after, "disconnected"); e != nil {
		t.Fatal(e)
	}
	// Empty transport is legacy webhook and must never start a socket.
	legacy := socketConfig(t, g.server.URL)
	legacy.Tenants[0].Bindings[0].Feishu.Mode = ""
	legacy.Tenants[0].Bindings[0].Feishu.VerificationTokenEnv = "VERIFY"
	current.Store(legacy)
	before := g.count.Load()
	closed := NewFeishuConnections(store, &live, nil, FeishuConnectionOptions{PollInterval: 20 * time.Millisecond})
	closed.Start(t.Context())
	time.Sleep(100 * time.Millisecond)
	closed.Close(t.Context())
	if g.count.Load() != before {
		t.Fatal("legacy webhook opened socket")
	}
}

func TestFeishuConnectionsConcurrentBurstDoesNotExhaustDBPool(t *testing.T) {
	t.Setenv("SOCKET_SECRET", "fixture-secret")
	gateway := socketGateway(t)
	cfg := socketConfig(t, gateway.server.URL)
	store, e := storemysql.Open(t.Context(), testutil.MySQLDSN(t))
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	if e = store.Migrate(t.Context()); e != nil {
		t.Fatal(e)
	}
	var burst atomic.Bool
	var firstSnapshot sync.Once
	live := *cfg
	live.Source = func() (*config.Config, error) {
		if burst.Load() {
			// Managed snapshot work needs another pool connection. Its short latency
			// lets the SDK deliver the entire burst before the first nested query.
			firstSnapshot.Do(func() { time.Sleep(75 * time.Millisecond) })
			query, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			if _, e := store.ListResources(query, "a"); e != nil {
				return nil, e
			}
		}
		return cfg, nil
	}
	manager := NewFeishuConnections(store, &live, nil, FeishuConnectionOptions{PollInterval: time.Second})
	manager.Start(t.Context())
	defer func() {
		shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if e := manager.Close(shutdown); e != nil {
			t.Error("shutdown hung after burst", e)
		}
	}()
	connection := gateway.connection(t)
	burst.Store(true)
	started := time.Now()
	const distinct = 40
	for i := 0; i < distinct; i++ {
		gateway.write(t, connection, fmt.Sprintf("burst-event-%d", i), fmt.Sprintf("burst-message-%d", i))
	}
	gateway.write(t, connection, "duplicate-envelope-1", "burst-message-0")
	gateway.write(t, connection, "duplicate-envelope-2", "burst-message-0")
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	for i := 0; i < distinct+2; i++ {
		select {
		case ack := <-gateway.ack:
			var response larkws.Response
			if e := json.Unmarshal(ack.Payload, &response); e != nil || response.StatusCode != 200 {
				t.Fatalf("burst ack %d was not successful: code=%d error=%v", i, response.StatusCode, e)
			}
		case <-deadline.C:
			t.Fatalf("only %d/%d acknowledgments completed under 3 seconds", i, distinct+2)
		}
	}
	t.Logf("acknowledged %d same-App frames in %s", distinct+2, time.Since(started))
	if elapsed := time.Since(started); elapsed >= 3*time.Second {
		t.Fatal("burst acknowledgments exceeded three seconds", elapsed)
	}
	runs, e := store.ListRuns(t.Context(), "a", core.ListOptions{Limit: 100})
	if e != nil || len(runs.Items) != distinct {
		t.Fatalf("expected %d distinct queued runs, got %d: %v", distinct, len(runs.Items), e)
	}
	counts := map[string]int{}
	for _, run := range runs.Items {
		counts[run.SourceRequestID]++
		if run.Status != "queued" {
			t.Fatal("business execution should not be part of socket acknowledgment")
		}
	}
	for id, count := range counts {
		if count != 1 {
			t.Fatalf("source %s queued %d times", id, count)
		}
	}
	// Canceling the owner while another burst is waiting must drain promptly.
	for i := 0; i < distinct; i++ {
		gateway.write(t, connection, fmt.Sprintf("cancel-event-%d", i), fmt.Sprintf("cancel-message-%d", i))
	}
	shutdown, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if e = manager.Close(shutdown); e != nil {
		t.Fatal("canceled burst did not join", e)
	}
}

func TestFeishuConnectionsManyAppsRetainDBPoolHeadroom(t *testing.T) {
	t.Setenv("SOCKET_SECRET", "fixture-secret")
	gateway := socketGateway(t)
	cfg := socketConfig(t, gateway.server.URL)
	const apps = 40
	initial := cfg.Tenants[0].Bindings[0]
	cfg.Tenants[0].Bindings = nil
	for i := 0; i < apps; i++ {
		b := initial
		f := *initial.Feishu
		b.ID = fmt.Sprintf("bot-%d", i)
		f.AppID = fmt.Sprintf("app-%d", i)
		f.BotOpenID = "bot-discovered"
		b.Feishu = &f
		cfg.Tenants[0].Bindings = append(cfg.Tenants[0].Bindings, b)
	}
	store, e := storemysql.Open(t.Context(), testutil.MySQLDSN(t))
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	if e = store.Migrate(t.Context()); e != nil {
		t.Fatal(e)
	}
	var burst atomic.Bool
	var firstSnapshot sync.Once
	live := *cfg
	live.Source = func() (*config.Config, error) {
		if burst.Load() {
			firstSnapshot.Do(func() { time.Sleep(75 * time.Millisecond) })
			query, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			if _, e := store.ListResources(query, "a"); e != nil {
				return nil, e
			}
		}
		return cfg, nil
	}
	manager := NewFeishuConnections(store, &live, nil, FeishuConnectionOptions{PollInterval: time.Second})
	manager.Start(t.Context())
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if e := manager.Close(ctx); e != nil {
			t.Error(e)
		}
	}()
	connections := make([]*websocket.Conn, apps)
	for i := range connections {
		connections[i] = gateway.connection(t)
	}
	burst.Store(true)
	started := time.Now()
	for i, c := range connections {
		gateway.write(t, c, fmt.Sprintf("multiapp-event-%d", i), fmt.Sprintf("multiapp-message-%d", i))
	}
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	for i := 0; i < apps; i++ {
		select {
		case ack := <-gateway.ack:
			var response larkws.Response
			if e := json.Unmarshal(ack.Payload, &response); e != nil || response.StatusCode != 200 {
				t.Fatalf("multi-app ack %d failed: code=%d error=%v", i, response.StatusCode, e)
			}
		case <-deadline.C:
			t.Fatalf("only %d/%d multi-app acks completed under 3 seconds", i, apps)
		}
	}
	t.Logf("acknowledged %d Apps in %s", apps, time.Since(started))
	if time.Since(started) >= 3*time.Second {
		t.Fatal("multi-app queue acceptance exceeded three seconds")
	}
	runs, e := store.ListRuns(t.Context(), "a", core.ListOptions{Limit: 100})
	if e != nil || len(runs.Items) != apps {
		t.Fatalf("expected %d queued runs, got %d: %v", apps, len(runs.Items), e)
	}
}
