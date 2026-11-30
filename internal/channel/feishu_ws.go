package channel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/secret"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	lark "github.com/larksuite/oapi-sdk-go/v3"
	larkcore "github.com/larksuite/oapi-sdk-go/v3/core"
	"github.com/larksuite/oapi-sdk-go/v3/event/dispatcher"
	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
	larkws "github.com/larksuite/oapi-sdk-go/v3/ws"
	"net/http"
	"sync"
	"time"
)

type FeishuConnectionOptions struct{ PollInterval, LeaseDuration time.Duration }
type FeishuConnections struct {
	// Reserve pool headroom for nested snapshot/queue queries and heartbeats.
	eventSlots chan struct{}
	store      *storemysql.Store
	cfg        *config.Config
	secrets    core.SecretResolver
	options    FeishuConnectionOptions
	owner      string
	ctx        context.Context
	cancel     context.CancelFunc
	done       chan struct{}
	mu         sync.Mutex
	started    bool
	once       sync.Once
}
type socketDesired struct {
	tenant                       config.Tenant
	binding                      config.Binding
	configHash, hash, credential string
	secretError                  bool
}
type socketRunning struct {
	desired socketDesired
	lease   core.FeishuConnectionLease
	cancel  context.CancelFunc
	done    chan struct{}
}

func NewFeishuConnections(store *storemysql.Store, cfg *config.Config, secrets core.SecretResolver, o FeishuConnectionOptions) *FeishuConnections {
	if o.PollInterval <= 0 {
		o.PollInterval = 2 * time.Second
	}
	if o.LeaseDuration <= 0 {
		o.LeaseDuration = 15 * time.Second
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &FeishuConnections{eventSlots: make(chan struct{}, 4), store: store, cfg: cfg, secrets: secrets, options: o, owner: core.NewID("feishu_owner"), ctx: ctx, cancel: cancel, done: make(chan struct{})}
}
func (m *FeishuConnections) Start(parent context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.started || m.ctx.Err() != nil {
		return
	}
	m.started = true
	go func() {
		defer m.once.Do(func() { close(m.done) })
		stop := context.AfterFunc(parent, m.cancel)
		defer stop()
		m.run()
	}()
}
func (m *FeishuConnections) Close(ctx context.Context) error {
	m.mu.Lock()
	m.cancel()
	if !m.started {
		m.once.Do(func() { close(m.done) })
	}
	m.mu.Unlock()
	select {
	case <-m.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func socketConfigHash(t config.Tenant, b config.Binding) string {
	raw, _ := json.Marshal(struct {
		Tenant  string
		Binding config.Binding
	}{t.ID, b})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func (m *FeishuConnections) desired(ctx context.Context) (map[string]socketDesired, error) {
	snapshot, e := m.cfg.Current()
	if e != nil {
		return nil, e
	}
	desired := map[string]socketDesired{}
	for _, t := range snapshot.Tenants {
		if t.Enabled != nil && !*t.Enabled {
			continue
		}
		for _, b := range t.Bindings {
			if b.Disabled || b.Kind != "feishu" || b.Feishu == nil || b.Feishu.Mode != "websocket" {
				continue
			}
			call, cancel := context.WithTimeout(ctx, 3*time.Second)
			credential, e := secret.Resolve(call, m.secrets, t.ID, "channel", b.Feishu.AppSecretEnv)
			cancel()
			d := socketDesired{tenant: t, binding: b, configHash: socketConfigHash(t, b), credential: credential.Value, secretError: e != nil || credential.Value == ""}
			sum := sha256.Sum256([]byte(d.configHash + "\x00" + credential.Value))
			d.hash = hex.EncodeToString(sum[:])
			desired[b.Feishu.AppID] = d
		}
	}
	return desired, nil
}
func (m *FeishuConnections) run() {
	active := map[string]*socketRunning{}
	stop := func(r *socketRunning) { r.cancel(); <-r.done }
	defer func() {
		for _, r := range active {
			stop(r)
		}
	}()
	ticker := time.NewTicker(m.options.PollInterval)
	defer ticker.Stop()
	for {
		if m.ctx.Err() != nil {
			return
		}
		desired, e := m.desired(m.ctx)
		if e != nil {
			desired = map[string]socketDesired{}
		}
		for app, r := range active {
			select {
			case <-r.done:
				delete(active, app)
			default:
				next, exists := desired[app]
				if !exists || next.hash != r.desired.hash {
					stop(r)
					delete(active, app)
				}
			}
		}
		for app, d := range desired {
			if active[app] != nil {
				continue
			}
			lease, e := m.store.AcquireFeishuConnection(m.ctx, d.tenant.ID, d.binding.ID, app, m.owner, m.options.LeaseDuration)
			if e != nil || lease == nil {
				continue
			}
			ctx, cancel := context.WithCancel(m.ctx)
			r := &socketRunning{desired: d, lease: *lease, cancel: cancel, done: make(chan struct{})}
			active[app] = r
			go m.serve(ctx, r)
		}
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func (m *FeishuConnections) serve(ctx context.Context, r *socketRunning) {
	defer close(r.done)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	state := "disconnected"
	defer func() {
		if _, _, e := m.cfg.LookupIngress(r.desired.binding.ID, "feishu"); e != nil {
			state = "disabled"
		}
		cleanup, done := context.WithTimeout(context.Background(), 3*time.Second)
		defer done()
		_ = m.store.ReleaseFeishuConnection(cleanup, r.lease, state)
	}()
	heartbeatDone := make(chan struct{})
	go func() {
		defer close(heartbeatDone)
		ticker := time.NewTicker(m.options.LeaseDuration / 3)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if e := m.store.RenewFeishuConnection(ctx, r.lease, m.options.LeaseDuration); e != nil {
					cancel()
					return
				}
			}
		}
	}()
	defer func() { cancel(); <-heartbeatDone }()
	status := func(value, code string) {
		call, done := context.WithTimeout(ctx, 3*time.Second)
		defer done()
		if e := m.store.SetFeishuConnectionStatus(call, r.lease, value, code); e != nil {
			cancel()
		}
	}
	if r.desired.secretError {
		state = "error"
		status(state, "CREDENTIAL_UNAVAILABLE")
		return
	}
	f := r.desired.binding.Feishu
	botID := f.BotOpenID
	if botID == "" && f.GroupPolicy != "all" {
		var e error
		botID, e = discoverFeishuBot(ctx, f, r.desired.credential)
		if e != nil {
			state = "error"
			status(state, "BOT_IDENTITY_UNAVAILABLE")
			return
		}
	}
	handler := dispatcher.NewEventDispatcher("", "")
	handler.Config.Logger = quietFeishuLogger{}
	// The SDK dispatches every event concurrently. Wait outside SQL so one App
	// never fills the pool with transactions blocked on its own lease row. Acquire
	// the app slot before the manager slot so a hot App cannot occupy global slots.
	appEvents := make(chan struct{}, 1)
	handler.OnP2MessageReceiveV1(func(_ context.Context, event *larkim.P2MessageReceiveV1) error {
		call, done := context.WithTimeout(ctx, 3*time.Second)
		defer done()
		if event.EventReq == nil {
			return core.Invalid("INVALID_CHANNEL_INPUT", "socket event body is missing")
		}
		select {
		case appEvents <- struct{}{}:
		case <-call.Done():
			return call.Err()
		}
		defer func() { <-appEvents }()
		select {
		case m.eventSlots <- struct{}{}:
		case <-call.Done():
			return call.Err()
		}
		defer func() { <-m.eventSlots }()
		return m.store.WithFeishuConnectionLease(call, r.lease, func() error { return m.acceptSocket(call, r.desired, botID, event.EventReq.Body) })
	})
	client := larkws.NewClient(f.AppID, r.desired.credential, larkws.WithDomain(f.APIBase), larkws.WithEventHandler(handler), larkws.WithLogger(quietFeishuLogger{}), larkws.WithHttpClient(&http.Client{Timeout: 10 * time.Second}), larkws.WithOnReady(func() { status("connected", "") }), larkws.WithOnReconnecting(func() { status("reconnecting", "") }), larkws.WithOnReconnected(func() { status("connected", "") }), larkws.WithOnError(func(error) { status("error", "CONNECTION_FAILED") }), larkws.WithOnDisconnected(func() {
		if ctx.Err() == nil {
			status("reconnecting", "")
		}
	}))
	defer client.Close()
	if e := client.Start(ctx); e != nil && ctx.Err() == nil {
		state = "error"
		status(state, "CONNECTION_FAILED")
	}
}
func (m *FeishuConnections) acceptSocket(ctx context.Context, d socketDesired, botID string, raw []byte) error {
	if len(raw) > 1<<20 {
		return core.Invalid("INVALID_CHANNEL_INPUT", "Feishu event exceeds 1 MiB")
	}
	tenant, binding, e := m.cfg.LookupIngress(d.binding.ID, "feishu")
	if e != nil {
		return e
	}
	if binding.Feishu == nil || binding.Feishu.Mode != "websocket" || binding.Feishu.AppID != d.binding.Feishu.AppID || socketConfigHash(tenant, binding) != d.configHash {
		return core.ErrLeaseLost
	}
	var payload feishuPayload
	if json.Unmarshal(raw, &payload) != nil || payload.Schema != "2.0" || payload.Header == nil {
		return core.Invalid("INVALID_CHANNEL_INPUT", "invalid Feishu socket event")
	}
	if payload.Header.AppID != binding.Feishu.AppID || binding.Feishu.TenantKey != "" && binding.Feishu.TenantKey != payload.Header.TenantKey {
		return authError()
	}
	copy := *binding.Feishu
	if copy.BotOpenID == "" {
		copy.BotOpenID = botID
	}
	binding.Feishu = &copy
	s := New(m.store, m.cfg).WithSecrets(m.secrets)
	_, e = s.feishuMessage(ctx, tenant, binding, payload)
	return e
}
func discoverFeishuBot(ctx context.Context, f *core.FeishuConfig, credential string) (string, error) {
	call, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// Identity discovery runs once per connection attempt. Do not reuse the
	// SDK's process-wide token cache: its monotonic TTL can outlive the remote
	// token after a machine sleeps, preventing every subsequent reconnect.
	client := lark.NewClient(f.AppID, credential, lark.WithEnableTokenCache(false), lark.WithOpenBaseUrl(f.APIBase), lark.WithLogger(quietFeishuLogger{}), lark.WithHttpClient(&http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}))
	token, e := client.GetTenantAccessTokenBySelfBuiltApp(call, &larkcore.SelfBuiltTenantAccessTokenReq{AppID: f.AppID, AppSecret: credential})
	if e != nil || token == nil || token.ApiResp == nil || token.StatusCode != http.StatusOK || !token.Success() || token.TenantAccessToken == "" || len(token.TenantAccessToken) > 8192 || token.Expire <= 0 {
		return "", core.Invalid("BOT_IDENTITY_UNAVAILABLE", "bot identity discovery failed")
	}
	res, e := client.Get(call, "/open-apis/bot/v3/info", nil, larkcore.AccessTokenTypeTenant, larkcore.WithTenantAccessToken(token.TenantAccessToken))
	if e != nil || res == nil || res.StatusCode != 200 {
		return "", core.Invalid("BOT_IDENTITY_UNAVAILABLE", "bot identity discovery failed")
	}
	var body struct {
		Code int `json:"code"`
		Bot  struct {
			OpenID string `json:"open_id"`
		} `json:"bot"`
	}
	if json.Unmarshal(res.RawBody, &body) != nil || body.Code != 0 || !opaqueID(body.Bot.OpenID) {
		return "", core.Invalid("BOT_IDENTITY_UNAVAILABLE", "bot identity discovery failed")
	}
	return body.Bot.OpenID, nil
}

// SDK diagnostics may include payloads, request headers or endpoint URLs. Only
// our fixed status codes are exposed; raw SDK logging is intentionally suppressed.
type quietFeishuLogger struct{}

func (quietFeishuLogger) Debug(context.Context, ...interface{}) {}
func (quietFeishuLogger) Info(context.Context, ...interface{})  {}
func (quietFeishuLogger) Warn(context.Context, ...interface{})  {}
func (quietFeishuLogger) Error(context.Context, ...interface{}) {}
