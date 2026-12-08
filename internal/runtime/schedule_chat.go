package runtime

import (
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

const scheduleToolKind = "schedule"

func isFeishuChat(run domain.Run) bool {
	return run.Kind == "chat" && run.User != "" && run.Origin != nil &&
		run.Origin.BindingID != "" && run.Origin.MessageID != "" && run.Origin.ChatID != "" &&
		run.App == "feishu:"+run.Origin.BindingID
}

func scheduleToolDefinitions() []domain.ToolDefinition {
	now := time.Now().In(time.FixedZone("Asia/Shanghai", 8*60*60)).Format("2006-01-02 Mon 15:04")
	return []domain.ToolDefinition{
		{
			Name: "schedule_create", Kind: scheduleToolKind,
			Description: "Create one recurring task from an explicit request in the current Feishu conversation. " +
				"Use the user's requested task, constraints, and output instructions in full. Derive a short name from the task if needed. " +
				"Ask only for missing or ambiguous task instructions or recurrence details. Call immediately when the request is clear. " +
				"The default time zone is Asia/Shanghai. Current time in that zone is " + now + ". " +
				"The results will be sent to this Feishu direct chat or group. Create at most one schedule per user message. " +
				"Call this tool for recurring requests. One-time dates or delays cannot be scheduled with this tool.",
			Schema: schema(`{"type":"object","properties":{
				"name":{"type":"string","description":"A short descriptive schedule name"},
				"instructions":{"type":"string","description":"Complete task instructions for each scheduled run"},
				"cron":{"type":"string","description":"The five-field cron expression in minute, hour, day of month, month, day of week order"},
				"timezone":{"type":"string","description":"IANA time zone, default Asia/Shanghai when omitted"}
			},"required":["name","instructions","cron"],"additionalProperties":false}`),
		},
		{
			Name: "schedule_pause", Kind: scheduleToolKind,
			Description: "Pause a schedule upon an explicit request from its creator in the same Feishu conversation. " +
				"Use the schedule ID or its exact name and ask for one if missing. Call immediately when the request is clear.",
			Schema: schema(`{"type":"object","properties":{"id_or_name":{"type":"string"}},"required":["id_or_name"],"additionalProperties":false}`),
		},
		{
			Name: "schedule_resume", Kind: scheduleToolKind,
			Description: "Resume a paused schedule upon an explicit request from its creator in the same Feishu conversation. Use the schedule ID or exact name. Future scheduled slots will run.",
			Schema:      schema(`{"type":"object","properties":{"id_or_name":{"type":"string"}},"required":["id_or_name"],"additionalProperties":false}`),
		},
	}
}

// A standalone schedule operation already has its reply from the persisted
// result. Turns using other tools continue through the normal model loop.
func completedScheduleReply(run domain.Run) string {
	if len(run.Tools) == 1 && run.Tools[0].Definition.Kind == scheduleToolKind && run.Tools[0].State == "succeeded" {
		return run.Tools[0].Result
	}
	return ""
}
