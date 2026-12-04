package feishu

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	larkdispatch "github.com/larksuite/oapi-sdk-go/v3/event/dispatcher"
	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
	larkws "github.com/larksuite/oapi-sdk-go/v3/ws"
	"gitlab.yosein.com/shawn/agent-core/internal/application"
	"gitlab.yosein.com/shawn/agent-core/internal/domain"
)

type bindingConfig struct {
	AppID           string   `json:"app_id"`
	Secret          string   `json:"secret_ref"`
	AgentID         string   `json:"agent_id"`
	GroupMode       string   `json:"group_mode"`
	GroupOperators  []string `json:"group_operators"`
	EnabledCommands []string `json:"enabled_commands"`
	BotOpenID       string   `json:"bot_open_id"`
	TenantKey       string   `json:"tenant_key"`
}

func decodeConfig(resource domain.Resource) (bindingConfig, error) {
	var cfg bindingConfig
	if json.Unmarshal(resource.Data, &cfg) != nil || !validOpaque(cfg.AppID, 192) || cfg.Secret == "" || cfg.AgentID == "" {
		return cfg, fmt.Errorf("%w: invalid Feishu configuration", domain.ErrInvalid)
	}
	if cfg.GroupMode == "" {
		cfg.GroupMode = "mention"
	}
	if cfg.GroupMode != "mention" && cfg.GroupMode != "all" {
		return cfg, fmt.Errorf("%w: invalid Feishu group mode", domain.ErrInvalid)
	}
	if cfg.BotOpenID != "" && !validOpaque(cfg.BotOpenID, 180) {
		return cfg, fmt.Errorf("%w: invalid Feishu bot open ID", domain.ErrInvalid)
	}
	return cfg, nil
}

type fileStore interface {
	PutFile(context.Context, string, string, string, string, string, io.Reader) (domain.File, error)
}

type durableDeliveries interface {
	BeginDelivery(context.Context, string) (int, error)
	CompleteDelivery(context.Context, string, int, string, string) error
	DeliverySource(context.Context, string, string, string) (string, string, error)
}

type Manager struct {
	store     application.Store
	secrets   domain.CredentialResolver
	files     fileStore
	http      *http.Client
	apiBase   string
	startOnce sync.Once
	done      chan struct{}

	mu      sync.Mutex
	status  map[string]connectionStatus
	tokenMu sync.Mutex
	tokens  map[[32]byte]tokenState
}

type connectionStatus struct {
	State, Error, DeliveryState string
	LastEvent, LastDelivery     time.Time
}

func New(store application.Store, secrets domain.CredentialResolver, files fileStore) *Manager {
	return &Manager{
		store: store, secrets: secrets, files: files, apiBase: "https://open.feishu.cn",
		http: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		done: make(chan struct{}), status: map[string]connectionStatus{}, tokens: map[[32]byte]tokenState{},
	}
}

func scopeKey(tenant, id string) string { return tenant + "\x00" + id }

func (m *Manager) Start(ctx context.Context) {
	m.startOnce.Do(func() {
		go func() {
			defer close(m.done)
			var workers sync.WaitGroup
			workers.Go(func() { m.reconcile(ctx) })
			workers.Go(func() { m.runInbox(ctx) })
			workers.Go(func() { poll(ctx, 750*time.Millisecond, m.deliveryBatch) })
			workers.Wait()
		}()
	})
}

func (m *Manager) Done() <-chan struct{} { return m.done }

func (m *Manager) Status(_ context.Context, tenant, id string) map[string]any {
	key := scopeKey(tenant, id)
	m.mu.Lock()
	status := m.status[key]
	m.mu.Unlock()
	if status.State == "" {
		status.State = "disconnected"
	}
	view := map[string]any{"connected": status.State == "connected", "state": status.State}
	if status.Error != "" {
		view["last_error"] = status.Error
	}
	if status.DeliveryState != "" {
		view["delivery_state"] = status.DeliveryState
	}
	if !status.LastEvent.IsZero() {
		view["last_event_at"] = status.LastEvent
	}
	if !status.LastDelivery.IsZero() {
		view["last_delivery_at"] = status.LastDelivery
	}
	return view
}

func (m *Manager) update(key string, change func(*connectionStatus)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	status := m.status[key]
	change(&status)
	m.status[key] = status
}

func (m *Manager) connection(key, state, detail string) {
	m.update(key, func(s *connectionStatus) { s.State, s.Error = state, detail })
}

func (m *Manager) Check(ctx context.Context, resource domain.Resource) (map[string]any, error) {
	cfg, err := decodeConfig(resource)
	if err != nil {
		return nil, err
	}
	secret, err := m.secret(ctx, resource.Tenant, cfg.Secret)
	if err != nil {
		return nil, err
	}
	bot, err := m.botIdentity(ctx, cfg, secret)
	if err != nil {
		return nil, err
	}
	if cfg.BotOpenID != "" && cfg.BotOpenID != bot {
		return nil, fmt.Errorf("%w: 配置的机器人 open_id 与应用身份不一致", domain.ErrInvalid)
	}
	return map[string]any{"ok": true, "bot_open_id": bot, "app_id": cfg.AppID}, nil
}

type socketSpec struct {
	resource    domain.Resource
	cfg         bindingConfig
	secret      string
	fingerprint [32]byte
}

type liveSocket struct {
	socketSpec
	cancel context.CancelFunc
	done   chan struct{}
}

func (m *Manager) reconcile(ctx context.Context) {
	active := map[string]*liveSocket{}
	var sockets sync.WaitGroup
	defer func() {
		for _, running := range active {
			running.cancel()
		}
		sockets.Wait()
	}()
	poll(ctx, 3*time.Second, func(ctx context.Context) {
		desired, invalid, err := m.socketSpecs(ctx)
		if err != nil {
			return
		}
		for key, current := range active {
			next, exists := desired[key]
			if !exists || current.fingerprint != next.fingerprint {
				current.cancel()
				continue
			}
			select {
			case <-current.done:
				delete(active, key)
			default:
			}
		}
		for key, current := range active {
			if _, exists := desired[key]; exists {
				continue
			}
			select {
			case <-current.done:
				delete(active, key)
				m.connection(key, "disabled", "")
			default:
			}
		}
		for key, reason := range invalid {
			m.connection(key, "error", reason)
		}
		for key, next := range desired {
			if current := active[key]; current != nil {
				select {
				case <-current.done:
					delete(active, key)
				default:
					continue
				}
			}
			socketCtx, cancel := context.WithCancel(ctx)
			current := &liveSocket{socketSpec: next, cancel: cancel, done: make(chan struct{})}
			active[key] = current
			sockets.Go(func() {
				defer close(current.done)
				defer cancel()
				m.serveSocket(socketCtx, key, next)
			})
		}
	})
}

func (m *Manager) socketSpecs(ctx context.Context) (map[string]socketSpec, map[string]string, error) {
	projects, err := m.store.ListResources(ctx, "", "tenant")
	if err != nil {
		return nil, nil, err
	}
	specs := map[string]socketSpec{}
	invalid := map[string]string{}
	apps := map[string]string{}
	for _, project := range projects {
		if !project.Enabled {
			continue
		}
		bindings, err := m.store.ListResources(ctx, project.ID, "feishu")
		if err != nil {
			return nil, nil, err
		}
		for _, resource := range bindings {
			if !resource.Enabled {
				continue
			}
			key := scopeKey(resource.Tenant, resource.ID)
			cfg, err := decodeConfig(resource)
			if err != nil {
				invalid[key] = "飞书绑定配置无效"
				continue
			}
			if prior, exists := apps[cfg.AppID]; exists {
				invalid[key] = "飞书 App ID 绑定重复"
				invalid[prior] = "飞书 App ID 绑定重复"
				delete(specs, prior)
				continue
			}
			apps[cfg.AppID] = key
			secret, err := m.secret(ctx, resource.Tenant, cfg.Secret)
			if err != nil {
				invalid[key] = err.Error()
				continue
			}
			payload, _ := json.Marshal([]any{resource.Version, resource.Data, secret})
			specs[key] = socketSpec{resource: resource, cfg: cfg, secret: secret, fingerprint: sha256.Sum256(payload)}
		}
	}
	return specs, invalid, nil
}

func (m *Manager) serveSocket(ctx context.Context, key string, spec socketSpec) {
	m.connection(key, "connecting", "")
	bot := spec.cfg.BotOpenID
	if bot == "" && spec.cfg.GroupMode == "mention" {
		call, cancel := context.WithTimeout(ctx, 8*time.Second)
		var err error
		bot, err = m.botIdentity(call, spec.cfg, spec.secret)
		cancel()
		if err != nil {
			if ctx.Err() == nil {
				m.connection(key, "error", err.Error())
			}
			return
		}
	}
	handler := larkdispatch.NewEventDispatcher("", "")
	handler.Config.Logger = quietLogger{}
	serial := make(chan struct{}, 1)
	handler.OnP2MessageReceiveV1(func(_ context.Context, event *larkim.P2MessageReceiveV1) error {
		call, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		select {
		case serial <- struct{}{}:
		case <-call.Done():
			return call.Err()
		}
		defer func() { <-serial }()
		if event == nil || event.EventReq == nil {
			return nil
		}
		in, accepted, err := decodeInbox(event.EventReq.Body, spec.resource, spec.cfg, bot)
		if errors.Is(err, domain.ErrInvalid) || errors.Is(err, domain.ErrUnauthorized) {
			return nil
		}
		if err != nil || !accepted {
			return err
		}
		binding, err := m.store.GetResource(call, in.Tenant, "feishu", in.BindingID, 0)
		if err != nil {
			return err
		}
		if !binding.Enabled || binding.Version != spec.resource.Version {
			return nil
		}
		project, err := m.store.GetResource(call, "", "tenant", in.Tenant, 0)
		if err != nil {
			return err
		}
		if !project.Enabled {
			return nil
		}
		fresh, err := m.store.PutInbox(call, in)
		if err == nil && fresh {
			m.update(key, func(s *connectionStatus) { s.LastEvent = time.Now().UTC() })
		}
		return err
	})
	client := larkws.NewClient(spec.cfg.AppID, spec.secret, larkws.WithDomain(m.apiBase), larkws.WithEventHandler(handler), larkws.WithHttpClient(m.http), larkws.WithLogger(quietLogger{}),
		larkws.WithOnReady(func() { m.connection(key, "connected", "") }),
		larkws.WithOnReconnected(func() { m.connection(key, "connected", "") }),
		larkws.WithOnReconnecting(func() { m.connection(key, "reconnecting", "") }),
		larkws.WithOnDisconnected(func() { m.connection(key, "disconnected", "") }),
		larkws.WithOnError(func(error) { m.connection(key, "error", "飞书长连接连接失败") }),
	)
	if err := client.Start(ctx); err != nil && ctx.Err() == nil {
		m.connection(key, "error", "飞书长连接连接失败")
	}
}

func poll(ctx context.Context, interval time.Duration, task func(context.Context)) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for ctx.Err() == nil {
		task(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (m *Manager) deliveryBatch(ctx context.Context) {
	outbox, ok := m.store.(durableDeliveries)
	if !ok {
		return
	}
	items, err := m.store.Deliveries(ctx, 16)
	if err != nil {
		return
	}
	for _, d := range items {
		call, cancel := context.WithTimeout(ctx, 60*time.Second)
		attempt, err := outbox.BeginDelivery(call, d.ID)
		if err != nil {
			cancel()
			continue
		}
		state, detail := m.deliver(call, outbox, d)
		cancel()
		persist, done := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		err = outbox.CompleteDelivery(persist, d.ID, attempt, state, detail)
		done()
		if err == nil {
			m.update(scopeKey(d.Tenant, d.BindingID), func(s *connectionStatus) {
				s.DeliveryState = state
				s.LastDelivery = time.Now().UTC()
				if detail != "" {
					s.Error = detail
				}
			})
		}
		if ctx.Err() != nil {
			return
		}
	}
}

func (m *Manager) deliver(ctx context.Context, outbox durableDeliveries, d application.Delivery) (string, string) {
	chat, payload, err := outbox.DeliverySource(ctx, d.Tenant, d.BindingID, d.MessageID)
	if errors.Is(err, domain.ErrNotFound) {
		return "failed", "飞书原始消息记录不可用"
	}
	if err != nil {
		return "retry", "读取飞书原始消息记录失败"
	}
	var meta inboxMetadata
	if json.Unmarshal([]byte(payload), &meta) != nil || meta.AppID == "" {
		return "failed", "飞书原始应用身份不可用"
	}
	project, err := m.store.GetResource(ctx, "", "tenant", d.Tenant, 0)
	if errors.Is(err, domain.ErrNotFound) || err == nil && !project.Enabled {
		return "failed", "飞书项目已停用"
	}
	if err != nil {
		return "retry", "读取飞书项目配置失败"
	}
	resource, err := m.store.GetResource(ctx, d.Tenant, "feishu", d.BindingID, 0)
	if errors.Is(err, domain.ErrNotFound) || err == nil && !resource.Enabled {
		return "failed", "飞书绑定已停用"
	}
	if err != nil {
		return "retry", "读取飞书绑定配置失败"
	}
	cfg, err := decodeConfig(resource)
	if err != nil || cfg.AppID != meta.AppID {
		return "failed", "飞书原始应用身份已变更或不可用"
	}
	secret, err := m.secret(ctx, d.Tenant, cfg.Secret)
	if err != nil {
		return "retry", err.Error()
	}
	return m.reply(ctx, cfg, secret, d, strings.Contains(chat, ":thread:"))
}

type quietLogger struct{}

func (quietLogger) Debug(context.Context, ...interface{}) {}
func (quietLogger) Info(context.Context, ...interface{})  {}
func (quietLogger) Warn(context.Context, ...interface{})  {}
func (quietLogger) Error(context.Context, ...interface{}) {}
