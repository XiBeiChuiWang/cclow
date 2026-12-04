package feishu

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"gitlab.yosein.com/shawn/agent-core/internal/application"
	"gitlab.yosein.com/shawn/agent-core/internal/domain"
)

type inboxMetadata struct {
	AppID          string `json:"app_id"`
	BindingVersion int64  `json:"binding_version"`
	Command        string `json:"command,omitempty"`
	Authorized     bool   `json:"authorized,omitempty"`
	FileKey        string `json:"file_key,omitempty"`
	FileName       string `json:"file_name,omitempty"`
}

type messageEvent struct {
	Schema string `json:"schema"`
	Header struct {
		AppID     string `json:"app_id"`
		EventType string `json:"event_type"`
		TenantKey string `json:"tenant_key"`
	} `json:"header"`
	Event struct {
		Sender struct {
			Type string `json:"sender_type"`
			ID   struct {
				OpenID string `json:"open_id"`
			} `json:"sender_id"`
		} `json:"sender"`
		Message struct {
			ID       string `json:"message_id"`
			ChatID   string `json:"chat_id"`
			ChatType string `json:"chat_type"`
			ThreadID string `json:"thread_id"`
			Type     string `json:"message_type"`
			Content  string `json:"content"`
			Mentions []struct {
				Key string `json:"key"`
				ID  struct {
					OpenID string `json:"open_id"`
				} `json:"id"`
			} `json:"mentions"`
		} `json:"message"`
	} `json:"event"`
}

func decodeInbox(raw []byte, resource domain.Resource, cfg bindingConfig, bot string) (application.Inbox, bool, error) {
	var event messageEvent
	if len(raw) > 1<<20 || json.Unmarshal(raw, &event) != nil || event.Schema != "2.0" {
		return application.Inbox{}, false, domain.ErrInvalid
	}
	if event.Header.AppID != cfg.AppID || cfg.TenantKey != "" && event.Header.TenantKey != cfg.TenantKey {
		return application.Inbox{}, false, domain.ErrUnauthorized
	}
	if event.Header.EventType != "im.message.receive_v1" || event.Event.Sender.Type != "user" {
		return application.Inbox{}, false, nil
	}
	msg := event.Event.Message
	actor := event.Event.Sender.ID.OpenID
	if !validOpaque(msg.ID, 256) || !validOpaque(msg.ChatID, 192) || !validOpaque(actor, 180) || (msg.ChatType != "group" && msg.ChatType != "p2p") {
		return application.Inbox{}, false, domain.ErrInvalid
	}
	if msg.Type != "text" && msg.Type != "image" && msg.Type != "file" {
		return application.Inbox{}, false, nil
	}
	chat := msg.ChatType + ":" + msg.ChatID
	if msg.ChatType == "group" && msg.ThreadID != "" {
		if !validOpaque(msg.ThreadID, 192) {
			return application.Inbox{}, false, domain.ErrInvalid
		}
		chat += ":thread:" + msg.ThreadID
	}
	if len(chat) > 256 {
		return application.Inbox{}, false, domain.ErrInvalid
	}
	var content struct {
		Text     string `json:"text"`
		Image    string `json:"image_key"`
		File     string `json:"file_key"`
		Filename string `json:"file_name"`
	}
	if json.Unmarshal([]byte(msg.Content), &content) != nil {
		return application.Inbox{}, false, domain.ErrInvalid
	}
	mentioned := false
	for _, mention := range msg.Mentions {
		if bot != "" && mention.ID.OpenID == bot {
			mentioned = true
			if mention.Key != "" {
				content.Text = strings.ReplaceAll(content.Text, mention.Key, "")
			}
		}
	}
	if msg.ChatType == "group" && cfg.GroupMode != "all" && !mentioned {
		return application.Inbox{}, false, nil
	}
	text := strings.TrimSpace(content.Text)
	meta := inboxMetadata{AppID: cfg.AppID, BindingVersion: resource.Version}
	switch msg.Type {
	case "text":
		if text == "" {
			return application.Inbox{}, false, nil
		}
		command, _, _ := strings.Cut(strings.NewReplacer("\t", " ", "\r", " ", "\n", " ").Replace(text), " ")
		if command == "/new" || command == "/compact" {
			meta.Command = command
			meta.Authorized = commandEnabled(cfg, command) && (msg.ChatType == "p2p" || slices.Contains(cfg.GroupOperators, actor))
			text = strings.TrimSpace(strings.TrimPrefix(text, command))
		}
	case "image":
		meta.FileKey = content.Image
	case "file":
		meta.FileKey = content.File
		meta.FileName = content.Filename
	}
	if msg.Type != "text" && !validOpaque(meta.FileKey, 256) {
		return application.Inbox{}, false, domain.ErrInvalid
	}
	payload, err := json.Marshal(meta)
	if err != nil {
		return application.Inbox{}, false, err
	}
	return application.Inbox{Tenant: resource.Tenant, BindingID: resource.ID, MessageID: msg.ID, ChatID: chat, Sender: actor, Kind: msg.Type, Text: text, Payload: string(payload)}, true, nil
}

func commandEnabled(cfg bindingConfig, command string) bool {
	if cfg.EnabledCommands == nil {
		return true
	}
	return slices.Contains(cfg.EnabledCommands, command)
}

func validOpaque(value string, max int) bool {
	if len(value) == 0 || len(value) > max {
		return false
	}
	for _, r := range value {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || strings.ContainsRune("_-.", r)) {
			return false
		}
	}
	return value != "." && value != ".."
}

func (m *Manager) processInbox(ctx context.Context, in application.Inbox) error {
	project, err := m.store.GetResource(ctx, "", "tenant", in.Tenant, 0)
	if errors.Is(err, domain.ErrNotFound) || err == nil && !project.Enabled {
		return m.store.CloseInbox(ctx, in)
	}
	if err != nil {
		return err
	}
	current, err := m.store.GetResource(ctx, in.Tenant, "feishu", in.BindingID, 0)
	if errors.Is(err, domain.ErrNotFound) || err == nil && !current.Enabled {
		return m.store.CloseInbox(ctx, in)
	}
	if err != nil {
		return err
	}
	cfg, err := decodeConfig(current)
	if err != nil {
		return m.store.CloseInbox(ctx, in)
	}
	var meta inboxMetadata
	if json.Unmarshal([]byte(in.Payload), &meta) != nil || meta.AppID != cfg.AppID {
		return m.store.CloseInbox(ctx, in)
	}
	if meta.Command != "" && (!meta.Authorized || !commandEnabled(cfg, meta.Command) || strings.HasPrefix(in.ChatID, "group:") && !slices.Contains(cfg.GroupOperators, in.Sender)) {
		return m.rejectInbox(ctx, in, "当前会话未授权执行该指令。")
	}

	agent, err := m.store.GetResource(ctx, in.Tenant, "agent", cfg.AgentID, 0)
	if errors.Is(err, domain.ErrNotFound) || err == nil && !agent.Enabled {
		return m.rejectInbox(ctx, in, "绑定的 Agent 当前不可用。")
	}
	if err != nil {
		return err
	}
	conversation, err := m.store.ChannelConversation(ctx, in, cfg.AgentID, meta.Command == "/new")
	if err != nil || meta.Command == "/new" {
		return err
	}
	kind := "chat"
	input := domain.Input{Text: in.Text}
	if meta.Command == "/compact" {
		kind = "compaction"
	}
	if meta.FileKey != "" {
		if m.files == nil {
			return m.rejectInbox(ctx, in, "当前服务未启用附件存储。")
		}
		secret, err := m.secret(ctx, in.Tenant, cfg.Secret)
		if err != nil {
			return err
		}
		file, err := m.download(ctx, cfg, secret, in, meta, conversation.ID)
		if errors.Is(err, domain.ErrInvalid) {
			return m.rejectInbox(ctx, in, "无法读取该消息的附件。")
		}
		if err != nil {
			return err
		}
		input.Attachments = []domain.Attachment{{FileID: file.ID}}
		input.Text = "已上传附件：" + file.Name
	}
	principal := domain.Principal{Tenant: in.Tenant, App: "feishu:" + in.BindingID, User: in.Sender}
	origin := &domain.Origin{BindingID: in.BindingID, MessageID: in.MessageID, ChatID: in.ChatID}
	digest := sha256.Sum256([]byte(in.MessageID))
	if _, err = m.store.Submit(ctx, principal, conversation.ID, input, kind, "feishu-"+hex.EncodeToString(digest[:]), origin); err != nil {
		return fmt.Errorf("submit Feishu message: %w", err)
	}
	return nil
}

type inboxRecovery interface {
	RetryInbox(context.Context, application.Inbox, string) error
	RejectInbox(context.Context, application.Inbox, string) error
}

func (m *Manager) rejectInbox(ctx context.Context, in application.Inbox, text string) error {
	recovery, ok := m.store.(inboxRecovery)
	if !ok {
		return errors.New("Feishu inbox recovery is unavailable")
	}
	return recovery.RejectInbox(ctx, in, text)
}

func (m *Manager) runInbox(ctx context.Context) {
	recovery, ok := m.store.(inboxRecovery)
	if !ok {
		return
	}
	const concurrency = 8
	type chat struct{ tenant, binding, id string }
	active := make(map[chat]bool)
	completed := make(chan chat, concurrency)
	var workers sync.WaitGroup
	defer workers.Wait()

	schedule := func() {
		if len(active) == concurrency || ctx.Err() != nil {
			return
		}
		query, cancel := context.WithTimeout(ctx, 2*time.Second)
		// The pending list can include each locally active chat head.
		pending, err := m.store.InboxPending(query, 2*concurrency)
		cancel()
		if err != nil {
			return
		}
		for _, in := range pending {
			if len(active) == concurrency {
				return
			}
			key := chat{tenant: in.Tenant, binding: in.BindingID, id: in.ChatID}
			if active[key] {
				continue
			}
			active[key] = true
			workers.Go(func() {
				defer func() { completed <- key }()
				m.attemptInbox(ctx, recovery, in)
			})
		}
	}
	ticker := time.NewTicker(750 * time.Millisecond)
	defer ticker.Stop()
	schedule()
	for {
		select {
		case <-ctx.Done():
			return
		case key := <-completed:
			delete(active, key)
		case <-ticker.C:
			schedule()
		}
	}
}

func (m *Manager) attemptInbox(ctx context.Context, recovery inboxRecovery, in application.Inbox) {
	attempt, cancel := context.WithTimeout(ctx, 20*time.Second)
	err := m.processInbox(attempt, in)
	timedOut := errors.Is(attempt.Err(), context.DeadlineExceeded)
	cancel()
	if err == nil || ctx.Err() != nil {
		return
	}
	detail := "飞书消息处理失败。"
	if timedOut {
		detail = "飞书消息处理超时。"
	}
	persist, done := context.WithTimeout(ctx, 3*time.Second)
	defer done()
	err = recovery.RetryInbox(persist, in, detail)
	status := "飞书消息处理失败，已记录本次尝试"
	if err != nil {
		status = "飞书消息处理失败，无法保存重试状态"
	}
	m.update(scopeKey(in.Tenant, in.BindingID), func(s *connectionStatus) { s.Error = status })
}
