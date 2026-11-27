package delivery

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

type reactionRecord struct {
	ID       string `json:"reaction_id"`
	Operator struct {
		Type string `json:"operator_type"`
		ID   string `json:"operator_id"`
	} `json:"operator"`
	Type struct {
		Emoji string `json:"emoji_type"`
	} `json:"reaction_type"`
}
type reactionResponse struct {
	Code *int `json:"code"`
	Data struct {
		reactionRecord
		Items     []reactionRecord `json:"items"`
		HasMore   bool             `json:"has_more"`
		PageToken string           `json:"page_token"`
	} `json:"data"`
}

func (s *Sender) reactionRequest(ctx context.Context, method, path, token, cacheKey string, body any) (reactionResponse, core.DeliveryOutcome) {
	status, headers, raw, err := s.requestFeishu(ctx, method, path, token, body)
	var response reactionResponse
	if err != nil {
		return response, core.DeliveryOutcome{Status: "retry", Error: deliveryError("FEISHU_FEEDBACK_UNCONFIRMED", "Feishu processing feedback could not be confirmed", true)}
	}
	parseErr := json.Unmarshal(raw, &response)
	out := core.DeliveryOutcome{HTTPStatus: status}
	code := -1
	if response.Code != nil {
		code = *response.Code
	}
	switch {
	case status == 401 || code == 99991663 || code == 99991668 || code == 99991661 || code == 99991664:
		s.mu.Lock()
		delete(s.tokens, cacheKey)
		s.mu.Unlock()
		out.Status = "retry"
		out.Error = deliveryError("FEISHU_TOKEN_EXPIRED", "Feishu token will refresh before feedback retry", true)
	case status == 408 || status == 429 || status >= 500 || code == 99991400 || code == 99991401 || code == 231015:
		out.Status = "retry"
		out.RetryAfter = RetryAfter(headers.Get("Retry-After"), time.Now())
		out.Error = deliveryError("FEISHU_FEEDBACK_RETRYABLE", "Feishu processing feedback is temporarily unavailable", true)
	case status == 403 || code == 99991672 || code == 99991679:
		out.Status = "blocked"
		out.Error = deliveryError("FEISHU_FEEDBACK_PERMISSION_REQUIRED", "Feishu message reaction permission is unavailable", false)
	case method == http.MethodDelete && (code == 231011 || code == 231003 || code == 230110 || code == 231004 || code == 231005):
		out.Status = "delivered"
	case status >= 200 && status < 300 && (parseErr != nil || response.Code == nil):
		out.Status = "retry"
		out.Error = deliveryError("FEISHU_FEEDBACK_UNCONFIRMED", "Feishu processing feedback response was invalid", true)
	case status >= 200 && status < 300 && parseErr == nil && response.Code != nil && code == 0:
		out.Status = "delivered"
	default:
		out.Status = "failed"
		out.Error = deliveryError("FEISHU_FEEDBACK_REJECTED", "Feishu rejected processing feedback", false)
	}
	return response, out
}

func (s *Sender) feishuFeedback(ctx context.Context, claim core.DeliveryClaim) (core.DeliveryOutcome, error) {
	state := core.FeishuFeedbackState{}
	if claim.FeishuFeedback != nil {
		state = *claim.FeishuFeedback
	}
	finish := func(out core.DeliveryOutcome) (core.DeliveryOutcome, error) {
		out.FeishuFeedback = &state
		return out, nil
	}
	f, reply := claim.Target.Feishu, claim.Target.Reply
	if f == nil || reply == nil || reply.MessageID == "" {
		return finish(core.DeliveryOutcome{Status: "failed", Error: deliveryError("INVALID_DELIVERY_TARGET", "Feishu feedback requires an original message", false)})
	}
	if claim.EventType == core.FeishuReceivedEvent && !claim.CreatedAt.IsZero() && time.Since(claim.CreatedAt) > 30*time.Second {
		return finish(core.DeliveryOutcome{Status: "delivered"})
	}
	if claim.EventType == core.FeishuFeedbackFinishedEvent && state.ReactionID == "" && !state.Uncertain {
		return finish(core.DeliveryOutcome{Status: "delivered"})
	}
	token, cacheKey, out, err := s.getFeishuToken(ctx, claim.TenantID, f)
	if err != nil {
		return out, err
	}
	if token == "" {
		return finish(out)
	}
	base := strings.TrimRight(f.APIBase, "/") + "/open-apis/im/v1/messages/" + url.PathEscape(reply.MessageID) + "/reactions"
	if claim.EventType == core.FeishuReceivedEvent {
		response, out := s.reactionRequest(ctx, http.MethodPost, base, token, cacheKey, map[string]any{"reaction_type": map[string]string{"emoji_type": "Typing"}})
		if out.Status == "blocked" && out.Error != nil && out.Error.Code == "FEISHU_FEEDBACK_PERMISSION_REQUIRED" {
			// Reuse deterministic message UUID and verified reply/thread destination.
			fallback, err := s.feishu(ctx, claim)
			fallback.FeishuFeedback = &state
			return fallback, err
		}
		if out.Status == "delivered" {
			if response.Data.ID == "" || len(response.Data.ID) > 256 {
				state.Uncertain = true
				return finish(core.DeliveryOutcome{Status: "retry", Error: deliveryError("FEISHU_FEEDBACK_UNCONFIRMED", "Feishu reaction ID was not returned", true)})
			}
			state.ReactionID = response.Data.ID
			state.Uncertain = false
			out.RemoteID = response.Data.ID
		} else if out.Status == "retry" {
			state.Uncertain = true
		}
		return finish(out)
	}
	if state.Uncertain && state.ReactionID == "" {
		// A crash may occur between remote creation and persisting reaction_id.
		// Match both app identity and emoji before deleting anything.
		pageToken := ""
		for pages := 0; pages < 20; pages++ {
			query := url.Values{"reaction_type": {"Typing"}, "page_size": {"50"}}
			if pageToken != "" {
				query.Set("page_token", pageToken)
			}
			response, out := s.reactionRequest(ctx, http.MethodGet, base+"?"+query.Encode(), token, cacheKey, nil)
			if out.Status != "delivered" {
				return finish(out)
			}
			if response.Data.Items == nil {
				return finish(core.DeliveryOutcome{Status: "retry", Error: deliveryError("FEISHU_FEEDBACK_UNCONFIRMED", "Feishu reaction recovery response did not include items", true)})
			}
			for _, item := range response.Data.Items {
				if item.Operator.Type == "app" && item.Operator.ID == f.AppID && item.Type.Emoji == "Typing" && item.ID != "" && len(item.ID) <= 256 {
					state.ReactionID = item.ID
					break
				}
			}
			if state.ReactionID != "" || !response.Data.HasMore {
				state.Uncertain = false
				break
			}
			if response.Data.PageToken == "" || response.Data.PageToken == pageToken || len(response.Data.PageToken) > 8192 {
				return finish(core.DeliveryOutcome{Status: "failed", Error: deliveryError("FEISHU_FEEDBACK_INVALID_PAGE", "Feishu reaction recovery returned invalid pagination", false)})
			}
			pageToken = response.Data.PageToken
		}
		if state.Uncertain {
			return finish(core.DeliveryOutcome{Status: "failed", Error: deliveryError("FEISHU_FEEDBACK_RECOVERY_LIMIT", "Feishu reaction recovery exceeded its page budget", false)})
		}
	}
	if state.ReactionID == "" {
		return finish(core.DeliveryOutcome{Status: "delivered"})
	}
	_, out = s.reactionRequest(ctx, http.MethodDelete, base+"/"+url.PathEscape(state.ReactionID), token, cacheKey, nil)
	return finish(out)
}
