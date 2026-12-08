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
	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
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

type scheduledDeliveries interface {
	AuthorizeScheduledDelivery(context.Context, string, int) error
}

type Manager struct {
	store     application.Store
	secrets   domain.CredentialResolver
	files     fileStore
	users     *application.UserService
	http      *http.Client
	apiBase   string
	startOnce sync.Once
	done      chan struct{}

	mu      sync.Mutex
	status  map[string]connectionStatus
	tokenMu sync.Mutex
	tokens  map[[32]byte]tokenState
}

func (m *Manager) SetUserService(users *application.UserService) {
	m.users = users
}

type connectionStatus struct {
	State, Error, DeliveryState string
	AuthLinkState               string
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
	if status.AuthLinkState != "" {
		view["auth_link_state"] = status.AuthLinkState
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
			payload, _ := json.Marshal([]string{cfg.AppID, cfg.BotOpenID, secret})
			specs[key] = socketSpec{resource: resource, cfg: cfg, secret: secret, fingerprint: sha256.Sum256(payload)}
		}
	}
	return specs, invalid, nil
}

func (m *Manager) serveSocket(ctx context.Context, key string, spec socketSpec) {
	m.connection(key, "connecting", "")
	bot := spec.cfg.BotOpenID
	botReady := make(chan struct{})
	var identityErr error
	discoverBot := func() {
		defer close(botReady)
		call, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		bot, identityErr = m.botIdentity(call, spec.cfg, spec.secret)
	}
	switch {
	case bot != "":
		close(botReady)
	case spec.cfg.GroupMode == "mention":
		discoverBot()
		if identityErr != nil {
			if ctx.Err() == nil {
				m.connection(key, "error", identityErr.Error())
			}
			return
		}
	default:
		// In all-messages mode, plain messages do not need bot identity.
		// Still resolve it so @bot /new and @bot /compact are recognized.
		go discoverBot()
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
		var botID string
		select {
		case <-botReady:
			botID = bot
		default:
			if event.Event != nil && event.Event.Message != nil && len(event.Event.Message.Mentions) > 0 {
				select {
				case <-botReady:
					botID = bot
				case <-call.Done():
					return call.Err()
				}
			}
		}
		return m.receiveSocketEvent(call, key, spec, event.EventReq.Body, botID)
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

// receiveSocketEvent reads the current routing policy without restarting an
// authenticated connection for Agent, command, or group policy edits.
func (m *Manager) receiveSocketEvent(ctx context.Context, key string, spec socketSpec, raw []byte, botID string) error {
	binding, err := m.store.GetResource(ctx, spec.resource.Tenant, "feishu", spec.resource.ID, 0)
	if errors.Is(err, domain.ErrNotFound) || err == nil && !binding.Enabled {
		return nil
	}
	if err != nil {
		return err
	}
	cfg, err := decodeConfig(binding)
	if err != nil || cfg.AppID != spec.cfg.AppID {
		return nil
	}
	if cfg.BotOpenID != "" {
		botID = cfg.BotOpenID
	}
	in, accepted, err := decodeInbox(raw, binding, cfg, botID)
	if errors.Is(err, domain.ErrInvalid) || errors.Is(err, domain.ErrUnauthorized) {
		return nil
	}
	if err != nil || !accepted {
		return err
	}
	project, err := m.store.GetResource(ctx, "", "tenant", in.Tenant, 0)
	if errors.Is(err, domain.ErrNotFound) || err == nil && !project.Enabled {
		return nil
	}
	if err != nil {
		return err
	}
	fresh, err := m.store.PutInbox(ctx, in)
	if err == nil && fresh {
		m.update(key, func(s *connectionStatus) { s.LastEvent = time.Now().UTC() })
	}
	return err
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
		state, detail, reactionID := m.deliver(call, outbox, d, attempt)
		cancel()
		persist, done := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		if reactions, ok := m.store.(processingReactions); ok && d.Kind == "processing_reaction" {
			err = reactions.CompleteProcessingReaction(persist, d.ID, attempt, state, detail, reactionID)
		} else {
			err = outbox.CompleteDelivery(persist, d.ID, attempt, state, detail)
		}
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

func (m *Manager) deliver(ctx context.Context, outbox durableDeliveries, d application.Delivery, attempt int) (state, detail, reactionID string) {
	var chat, appID string
	switch d.Kind {
	case "scheduled":
		target := d.Target
		if target == nil || target.AppID == "" || target.BindingID == "" || target.BindingID != d.BindingID ||
			!validScheduledRecipient(target.RecipientType, target.RecipientID) {
			return "failed", "飞书定时通知接收方无效", ""
		}
		appID = target.AppID
	case "final", "processing_reaction":
		source, payload, err := outbox.DeliverySource(ctx, d.Tenant, d.BindingID, d.MessageID)
		if errors.Is(err, domain.ErrNotFound) {
			return "failed", "飞书原始消息记录不可用", ""
		}
		if err != nil {
			return "retry", "读取飞书原始消息记录失败", ""
		}
		var meta inboxMetadata
		if json.Unmarshal([]byte(payload), &meta) != nil || meta.AppID == "" {
			return "failed", "飞书原始应用身份不可用", ""
		}
		chat, appID = source, meta.AppID
	default:
		return "failed", "飞书投递类型无效", ""
	}
	project, err := m.store.GetResource(ctx, "", "tenant", d.Tenant, 0)
	if errors.Is(err, domain.ErrNotFound) || err == nil && !project.Enabled {
		return "failed", "飞书项目已停用", ""
	}
	if err != nil {
		return "retry", "读取飞书项目配置失败", ""
	}
	resource, err := m.store.GetResource(ctx, d.Tenant, "feishu", d.BindingID, 0)
	if errors.Is(err, domain.ErrNotFound) || err == nil && !resource.Enabled {
		return "failed", "飞书绑定已停用", ""
	}
	if err != nil {
		return "retry", "读取飞书绑定配置失败", ""
	}
	cfg, err := decodeConfig(resource)
	if err != nil || cfg.AppID != appID {
		return "failed", "飞书原始应用身份已变更或不可用", ""
	}
	secret, err := m.secret(ctx, d.Tenant, cfg.Secret)
	if err != nil {
		return "retry", err.Error(), ""
	}
	var authorizeReply func() error
	switch d.Kind {
	case "scheduled":
		authorizer, ok := outbox.(scheduledDeliveries)
		if !ok {
			return "retry", "无法登记飞书定时通知请求", ""
		}
		state, detail = m.sendScheduled(ctx, cfg, secret, d, func() error {
			return authorizer.AuthorizeScheduledDelivery(ctx, d.ID, attempt)
		})
		return state, detail, ""
	case "processing_reaction":
		reactions, ok := m.store.(processingReactions)
		if !ok {
			return "failed", "飞书处理中表情无法持久化", ""
		}
		return m.addProcessingReaction(ctx, cfg, secret, d.MessageID, func() error {
			return reactions.AuthorizeProcessingReaction(ctx, d.ID, attempt)
		})
	case "final":
		reactions, ok := m.store.(processingReactions)
		if !ok {
			return "retry", "无法核对飞书处理中表情", ""
		}
		if err := m.clearProcessingReaction(ctx, reactions, d, attempt, cfg, secret); err != nil {
			return "retry", err.Error(), ""
		}
		authorizeReply = func() error { return reactions.AuthorizeFinalReply(ctx, d.ID, attempt) }
	}
	state, detail = m.reply(ctx, cfg, secret, d, strings.Contains(chat, ":thread:"), authorizeReply)
	return state, detail, ""
}

func validScheduledRecipient(kind, id string) bool {
	if len(id) <= 3 || !validOpaque(id, 193) || strings.Contains(id, ".") {
		return false
	}
	return kind == "chat_id" && strings.HasPrefix(id, "oc_") || kind == "open_id" && strings.HasPrefix(id, "ou_")
}

type quietLogger struct{}

func (quietLogger) Debug(context.Context, ...interface{}) {}
func (quietLogger) Info(context.Context, ...interface{})  {}
func (quietLogger) Warn(context.Context, ...interface{})  {}
func (quietLogger) Error(context.Context, ...interface{}) {}
