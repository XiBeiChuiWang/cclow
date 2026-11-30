package core

import (
	"fmt"
	"time"
)

type ContextPolicy struct {
	TriggerRatio       float64 `json:"trigger_ratio,omitempty"`
	KeepRecentTokens   int     `json:"keep_recent_tokens,omitempty"`
	SummaryTokens      int     `json:"summary_tokens,omitempty"`
	SafetyTokens       int     `json:"safety_tokens,omitempty"`
	MaxCompactions     int     `json:"max_compactions,omitempty"`
	MaxSummaryAttempts int     `json:"max_summary_attempts,omitempty"`
}

func (p ContextPolicy) Normalize(m ModelConfig) (ContextPolicy, error) {
	window := m.ContextWindow
	if window == 0 {
		window = 64000
	}
	output := m.MaxOutputTokens
	if output == 0 {
		output = min(4096, window/4)
	}
	if p.TriggerRatio == 0 {
		p.TriggerRatio = .8
	}
	if p.KeepRecentTokens == 0 {
		p.KeepRecentTokens = window / 4
	}
	if p.SummaryTokens == 0 {
		p.SummaryTokens = min(2048, window/8)
	}
	if p.SafetyTokens == 0 {
		p.SafetyTokens = min(1024, window/10)
	}
	if p.MaxCompactions == 0 {
		p.MaxCompactions = 8
	}
	if p.MaxSummaryAttempts == 0 {
		p.MaxSummaryAttempts = 2
	}
	if window < 1024 || output < 1 || p.TriggerRatio < .5 || p.TriggerRatio > .95 || p.SafetyTokens < 16 || p.SummaryTokens < 32 || p.KeepRecentTokens < 32 || p.SummaryTokens+p.KeepRecentTokens+p.SafetyTokens+output >= window || p.MaxCompactions < 1 || p.MaxCompactions > 64 || p.MaxSummaryAttempts < 1 || p.MaxSummaryAttempts > 5 {
		return p, fmt.Errorf("invalid context budget or compaction limits")
	}
	return p, nil
}

type ContextState struct {
	Messages       []Message
	Compaction     *Compaction
	LastMessageSeq string
	// Truncated means Messages is a bounded prefix, usable only for compaction.
	Truncated bool
	Focus     string
}
type Compaction struct {
	ID                     string    `json:"id"`
	TenantID               string    `json:"tenant_id"`
	ConversationID         string    `json:"conversation_id"`
	RunID                  string    `json:"run_id"`
	Summary                string    `json:"summary"`
	CoveredUntilSeq        string    `json:"covered_until_seq"`
	FirstKeptSeq           string    `json:"first_kept_seq"`
	BaseCompactionID       string    `json:"base_compaction_id,omitempty"`
	SourceConfigVersion    string    `json:"source_config_version"`
	ModelAttemptID         string    `json:"model_attempt_id"`
	StrategyVersion        string    `json:"strategy_version"`
	Usage                  Usage     `json:"usage"`
	EstimatedSummaryTokens int       `json:"estimated_summary_tokens"`
	EstimatedInputTokens   int       `json:"estimated_input_tokens"`
	CreatedAt              time.Time `json:"created_at"`
}
