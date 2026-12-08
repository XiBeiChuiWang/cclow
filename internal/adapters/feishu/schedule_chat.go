package feishu

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type scheduleChatExecutor struct {
	manager *Manager
	service application.ScheduleChatService
}

type scheduleChatSource struct {
	owner, requestKey string
	target            domain.DeliveryTarget
	userID            string
}

// ScheduleTools executes schedule requests against the authenticated chat that
// submitted the run. The model never supplies the owner or delivery target.
func (m *Manager) ScheduleTools(service application.ScheduleChatService) domain.Executor {
	if service == nil {
		return nil
	}
	return &scheduleChatExecutor{manager: m, service: service}
}

func (e *scheduleChatExecutor) source(ctx context.Context, run domain.Run) (scheduleChatSource, bool) {
	origin := run.Origin
	// Submit binds the run's sender and conversation to the inbox receipt.
	if run.Kind != "chat" || run.ProjectUserID == "" || origin == nil || origin.BindingID == "" || origin.MessageID == "" ||
		run.App != "feishu:"+origin.BindingID || !strings.HasPrefix(run.User, "ou_") || len(run.User) <= 3 || !validOpaque(run.User, 180) {
		return scheduleChatSource{}, false
	}
	receipts, ok := e.manager.store.(interface {
		DeliverySource(context.Context, string, string, string) (string, string, error)
	})
	if !ok {
		return scheduleChatSource{}, false
	}
	chat, payload, err := receipts.DeliverySource(ctx, run.Tenant, origin.BindingID, origin.MessageID)
	var meta inboxMetadata
	if err != nil || chat == "" || chat != origin.ChatID || json.Unmarshal([]byte(payload), &meta) != nil || meta.AppID == "" || meta.Command != "" {
		return scheduleChatSource{}, false
	}
	resource, err := e.manager.store.GetResource(ctx, run.Tenant, "feishu", origin.BindingID, 0)
	if err != nil || !resource.Enabled {
		return scheduleChatSource{}, false
	}
	cfg, err := decodeConfig(resource)
	if err != nil || cfg.AppID != meta.AppID {
		return scheduleChatSource{}, false
	}
	target := domain.DeliveryTarget{BindingID: origin.BindingID, AppID: cfg.AppID}
	chatType, chatID, _ := strings.Cut(chat, ":")
	switch chatType {
	case "p2p":
		if !validOpaque(chatID, 192) {
			return scheduleChatSource{}, false
		}
		target.RecipientType, target.RecipientID = "open_id", run.User
	case "group":
		groupID, threadID, topic := strings.Cut(chatID, ":thread:")
		if !strings.HasPrefix(groupID, "oc_") || len(groupID) <= 3 || !validOpaque(groupID, 192) || topic && !validOpaque(threadID, 192) {
			return scheduleChatSource{}, false
		}
		target.RecipientType, target.RecipientID = "chat_id", groupID
	default:
		return scheduleChatSource{}, false
	}
	return scheduleChatSource{
		owner:      scheduleChatKey(origin.BindingID, cfg.AppID, run.User, chat),
		requestKey: scheduleChatKey(origin.BindingID, origin.MessageID),
		target:     target,
		userID:     run.ProjectUserID,
	}, true
}

func scheduleChatKey(parts ...string) string {
	digest := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return "feishu:" + hex.EncodeToString(digest[:])
}

func (e *scheduleChatExecutor) Execute(ctx context.Context, in domain.Invocation) domain.ToolResult {
	source, ok := e.source(ctx, in.Run)
	if !ok {
		return domain.ToolResult{State: "failed", Text: "无法核实此飞书会话的原始消息。"}
	}
	switch in.Call.Name {
	case "schedule_create":
		for _, call := range in.Run.Tools {
			if call.ID != in.Call.ID && call.Name == "schedule_create" && call.State == "succeeded" {
				return domain.ToolResult{State: "failed", Text: "一条飞书消息可创建一个定时计划。请单独发送另一个计划的创建请求。"}
			}
		}
		var args struct {
			Name         string `json:"name"`
			Instructions string `json:"instructions"`
			Cron         string `json:"cron"`
			Timezone     string `json:"timezone"`
		}
		if !decodeScheduleArguments(in.Call.Arguments, &args) {
			return domain.ToolResult{State: "failed", Text: "定时计划参数无效。"}
		}
		if strings.TrimSpace(args.Timezone) == "" {
			args.Timezone = "Asia/Shanghai"
		}
		var personal *domain.PersonalScheduleIdentity
		if source.target.RecipientType == "open_id" {
			personal = &domain.PersonalScheduleIdentity{UserID: source.userID, BindingID: source.target.BindingID,
				AppID: source.target.AppID, OpenID: source.target.RecipientID}
		}
		plan, err := e.service.CreateFromChat(ctx, domain.Schedule{
			Tenant: in.Run.Tenant, AgentID: in.Run.AgentID, CreatedBy: source.owner, Delivery: &source.target,
			Name: args.Name, Instructions: args.Instructions, Cron: args.Cron, Timezone: args.Timezone, Enabled: true,
			CreatorUserID: source.userID, Personal: personal,
		}, source.requestKey)
		if err != nil {
			return scheduleChatError(err, "机器人或 Agent 配置已变更，请重新发送创建请求。")
		}
		return scheduleCreatedReply(plan, source.target)
	case "schedule_pause", "schedule_resume":
		var args struct {
			IDOrName string `json:"id_or_name"`
		}
		if !decodeScheduleArguments(in.Call.Arguments, &args) || strings.TrimSpace(args.IDOrName) == "" {
			return domain.ToolResult{State: "failed", Text: "请提供计划 ID 或完整名称。"}
		}
		if in.Call.Name == "schedule_resume" {
			resumer, ok := e.service.(interface {
				ResumeFromChat(context.Context, string, string, string) (domain.Schedule, error)
			})
			if !ok {
				return domain.ToolResult{State: "failed", Text: "定时计划恢复暂不可用。"}
			}
			plan, err := resumer.ResumeFromChat(ctx, in.Run.Tenant, source.owner, args.IDOrName)
			if err != nil {
				return scheduleChatError(err, "有多个同名计划，请提供计划 ID。")
			}
			return scheduleCreatedReply(plan, source.target)
		}
		plan, err := e.service.PauseFromChat(ctx, in.Run.Tenant, source.owner, args.IDOrName)
		if err != nil {
			return scheduleChatError(err, "有多个同名计划，请提供计划 ID。")
		}
		return domain.ToolResult{State: "succeeded", Text: fmt.Sprintf("已暂停定时计划「%s」。\n\n计划 ID `%s`", scheduleNameText(plan.Name), plan.ID)}
	default:
		return domain.ToolResult{State: "failed", Text: "未知的定时计划操作。"}
	}
}

func decodeScheduleArguments(data json.RawMessage, out any) bool {
	if !json.Valid(data) {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(out) == nil
}

func (e *scheduleChatExecutor) Inspect(ctx context.Context, in domain.Invocation) (domain.ToolResult, bool) {
	if in.Call.Name != "schedule_create" {
		return domain.ToolResult{}, false
	}
	source, ok := e.source(ctx, in.Run)
	if !ok {
		return domain.ToolResult{}, false
	}
	plan, err := e.service.FindChatCreation(ctx, in.Run.Tenant, source.requestKey)
	if err != nil || plan.CreatedBy != source.owner {
		return domain.ToolResult{}, false
	}
	return scheduleCreatedReply(plan, source.target), true
}

func scheduleChatError(err error, conflictMessage string) domain.ToolResult {
	switch {
	case errors.Is(err, domain.ErrUserDisabled):
		return domain.ToolResult{State: "failed", Text: "当前项目用户已停用。"}
	case errors.Is(err, domain.ErrInvalid):
		detail, ok := strings.CutPrefix(err.Error(), domain.ErrInvalid.Error()+": ")
		if !ok {
			detail = "定时计划参数无效。"
		}
		return domain.ToolResult{State: "failed", Text: detail}
	case errors.Is(err, domain.ErrNotFound):
		return domain.ToolResult{State: "failed", Text: "找不到可在此会话操作的计划或所需配置。"}
	case errors.Is(err, domain.ErrConflict):
		return domain.ToolResult{State: "failed", Text: conflictMessage}
	default:
		return domain.ToolResult{State: "unknown", Text: "暂时无法确认定时计划的变更是否已保存。"}
	}
}

func scheduleCreatedReply(plan domain.Schedule, source domain.DeliveryTarget) domain.ToolResult {
	text := fmt.Sprintf("已保存定时计划「%s」。\n\n计划 ID `%s`", scheduleNameText(plan.Name), plan.ID)
	if !plan.Enabled {
		text += "\n计划当前已暂停。"
	} else if plan.NextFireAt != nil {
		when := plan.NextFireAt.UTC().Format("2006-01-02 15:04 UTC")
		if loc, err := time.LoadLocation(plan.Timezone); err == nil {
			when = plan.NextFireAt.In(loc).Format("2006-01-02 15:04") + " " + plan.Timezone
		}
		text += "\n下次执行 " + when
	}
	if d := plan.Delivery; d != nil {
		recipient := "计划中保存的飞书会话"
		if d.BindingID == source.BindingID && d.AppID == source.AppID && d.RecipientType == source.RecipientType && d.RecipientID == source.RecipientID {
			recipient = "当前飞书群"
			if d.RecipientType == "open_id" {
				recipient = "当前飞书私聊"
			}
		}
		text += "\n结果发送至" + recipient
	}
	if plan.PersonalExecution {
		text += "\n个人 CLI 将使用你的授权。"
	}
	return domain.ToolResult{State: "succeeded", Text: text}
}

// Keep schedule names on one line and render them as literal text in the card.
func scheduleNameText(name string) string {
	escape := strings.NewReplacer(
		"\\", `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "~", `\~`, "[", `\[`, "]", `\]`,
		"<", "&lt;", ">", "&gt;",
	)
	return escape.Replace(strings.Join(strings.Fields(name), " "))
}
