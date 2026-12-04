package model

import (
	"context"
	"strings"

	"gitlab.yosein.com/shawn/agent-core/internal/domain"
)

// Demo is a deterministic model for local runs without external credentials.
type Demo struct{}

var _ domain.Model = Demo{}

func (Demo) Generate(ctx context.Context, r domain.ModelRequest, emit func(string)) (domain.ModelResponse, error) {
	if err := ctx.Err(); err != nil {
		return domain.ModelResponse{}, err
	}
	var latest string
	var history []string
	hasAtlas := strings.Contains(strings.ToLower(r.Prompt), "atlas")
	for _, m := range r.Messages {
		if strings.Contains(strings.ToLower(m.Text), "atlas") {
			hasAtlas = true
		}
		if m.Role == "user" && strings.TrimSpace(m.Text) != "" {
			latest = strings.TrimSpace(m.Text)
			history = append(history, latest)
		}
	}
	prompt := strings.ToLower(strings.TrimSpace(r.Prompt))
	summary := strings.HasPrefix(prompt, "summariz") || strings.HasPrefix(prompt, "生成摘要") || strings.HasPrefix(prompt, "压缩对话")
	answer := "已收到。"
	switch {
	case summary && hasAtlas:
		answer = "用户确认了项目代号 Atlas。"
	case summary && len(history) > 0:
		answer = "对话要点：" + clip(strings.Join(history, "；"), 120)
	case summary:
		answer = "暂无需要保留的用户输入。"
	case hasAtlas:
		answer = "项目代号是 Atlas。"
	case latest != "":
		answer = "已收到：" + clip(latest, 240)
	}
	if emit != nil {
		emit(answer)
	}
	return domain.ModelResponse{Text: answer}, nil
}

func clip(value string, n int) string {
	runes := []rune(value)
	if len(runes) <= n {
		return value
	}
	return string(runes[:n]) + "…"
}
