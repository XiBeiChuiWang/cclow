package feishu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"gitlab.yosein.com/shawn/cclow/internal/application"
)

const processingEmoji = "OnIt"

type processingReactions interface {
	AuthorizeProcessingReaction(context.Context, string, int) error
	AuthorizeFinalReply(context.Context, string, int) error
	CompleteProcessingReaction(context.Context, string, int, string, string, string) error
	ProcessingReaction(context.Context, application.Delivery) (id, state string, err error)
	RecordProcessingReaction(context.Context, string, int, string) error
	ConfirmReactionRemoval(context.Context, string, int) error
}

type reaction struct {
	ID       string `json:"reaction_id"`
	Operator struct {
		ID   string `json:"operator_id"`
		Type string `json:"operator_type"`
	} `json:"operator"`
	Type struct {
		Emoji string `json:"emoji_type"`
	} `json:"reaction_type"`
}

type reactionResponse struct {
	Code *int     `json:"code"`
	Data reaction `json:"data"`
}

func reactionPath(messageID string) string {
	return "/open-apis/im/v1/messages/" + url.PathEscape(messageID) + "/reactions"
}

func (m *Manager) addProcessingReaction(ctx context.Context, cfg bindingConfig, secret, messageID string, authorize func() error) (state, detail, reactionID string) {
	if !validOpaque(messageID, 256) {
		return "failed", "飞书原始消息标识无效", ""
	}
	token, err := m.tenantToken(ctx, cfg, secret)
	if err != nil {
		return "retry", err.Error(), ""
	}
	payload, _ := json.Marshal(map[string]map[string]string{
		"reaction_type": {"emoji_type": processingEmoji},
	})
	if err := authorize(); err != nil {
		return "retry", "无法登记飞书处理中表情添加请求", ""
	}
	response, err := m.request(ctx, http.MethodPost, reactionPath(messageID), token, payload)
	if err != nil {
		return "unknown", "飞书处理中表情添加结果未知", ""
	}
	defer response.Body.Close()
	var result reactionResponse
	err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result)
	code := -1
	if result.Code != nil {
		code = *result.Code
	}
	switch {
	case response.StatusCode == http.StatusTooManyRequests || code == 230020 || code == 99991400:
		return "retry", "飞书处理中表情触发限流", ""
	case response.StatusCode == http.StatusUnauthorized || reactionTokenExpired(code):
		m.discardToken(cfg, secret, token)
		return "retry", "飞书应用令牌失效", ""
	case code == 231015:
		return "unknown", "飞书仍在处理表情添加请求", ""
	case response.StatusCode == http.StatusRequestTimeout || response.StatusCode >= 500:
		return "unknown", "飞书处理中表情添加结果未知", ""
	case response.StatusCode >= 400 || code == 99991672:
		return "failed", fmt.Sprintf("飞书拒绝添加处理中表情，HTTP %d，错误码 %d", response.StatusCode, code), ""
	case err == nil && response.StatusCode == http.StatusOK && code == 0 && validOpaque(result.Data.ID, 256):
		return "sent", "", result.Data.ID
	default:
		return "unknown", "飞书处理中表情添加结果无法核实", ""
	}
}

func reactionTokenExpired(code int) bool {
	return code == 99991663 || code == 99991664 || code == 99991668
}

func reactionMessageRemoved(code int) bool {
	return code == 230110 || code == 231003 || code == 231005 || code == 232009
}

func (m *Manager) clearProcessingReaction(ctx context.Context, store processingReactions, d application.Delivery, attempt int, cfg bindingConfig, secret string) error {
	id, state, err := store.ProcessingReaction(ctx, d)
	if err != nil {
		return errors.New("无法读取飞书处理中表情记录")
	}
	if state == "" || id == "" && (state == "queued" || state == "failed" || state == "skipped") {
		return nil
	}
	if state == "sending" || !validOpaque(d.MessageID, 256) {
		return errors.New("飞书处理中表情的添加尚未结算")
	}
	token, err := m.tenantToken(ctx, cfg, secret)
	if err != nil {
		return err
	}
	if id == "" {
		ids, removed, err := m.listProcessingReactions(ctx, cfg, secret, token, d.MessageID, "")
		if err != nil {
			return err
		}
		if removed {
			return store.ConfirmReactionRemoval(ctx, d.ID, attempt)
		}
		if len(ids) != 1 {
			// An empty read cannot rule out a create request that is still
			// being processed after its original HTTP connection was lost.
			return errors.New("飞书处理中表情的添加结果仍需核实")
		}
		id = ids[0]
		if err := store.RecordProcessingReaction(ctx, d.ID, attempt, id); err != nil {
			return errors.New("无法保存飞书处理中表情标识")
		}
	}
	if err := m.removeProcessingReaction(ctx, cfg, secret, token, d.MessageID, id); err != nil {
		return err
	}
	if err := store.ConfirmReactionRemoval(ctx, d.ID, attempt); err != nil {
		return errors.New("无法保存飞书处理中表情清除结果")
	}
	return nil
}

func (m *Manager) removeProcessingReaction(ctx context.Context, cfg bindingConfig, secret, token, messageID, id string) error {
	if !validOpaque(id, 256) {
		return errors.New("飞书处理中表情标识无效")
	}
	response, err := m.request(ctx, http.MethodDelete, reactionPath(messageID)+"/"+url.PathEscape(id), token, nil)
	if err == nil {
		var body reactionResponse
		decoded := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&body)
		response.Body.Close()
		if response.StatusCode == http.StatusUnauthorized || body.Code != nil && reactionTokenExpired(*body.Code) {
			m.discardToken(cfg, secret, token)
			return errors.New("飞书应用令牌失效")
		}
		if decoded == nil && body.Code != nil &&
			(response.StatusCode == http.StatusOK && *body.Code == 0 || reactionMessageRemoved(*body.Code)) {
			return nil
		}
	}
	ids, removed, lookup := m.listProcessingReactions(ctx, cfg, secret, token, messageID, id)
	if lookup != nil {
		return lookup
	}
	if removed {
		return nil
	}
	for _, active := range ids {
		if active == id {
			return errors.New("飞书处理中表情尚未移除")
		}
	}
	return nil
}

func (m *Manager) listProcessingReactions(ctx context.Context, cfg bindingConfig, secret, token, messageID, knownID string) ([]string, bool, error) {
	params := url.Values{"reaction_type": {processingEmoji}, "page_size": {"50"}}
	var ids []string
	cursors := map[string]bool{}
	for range 10 {
		response, err := m.request(ctx, http.MethodGet, reactionPath(messageID)+"?"+params.Encode(), token, nil)
		if err != nil {
			return nil, false, errors.New("无法核对飞书处理中表情")
		}
		var body struct {
			Code *int `json:"code"`
			Data *struct {
				Items []reaction `json:"items"`
				More  bool       `json:"has_more"`
				Next  string     `json:"page_token"`
			} `json:"data"`
		}
		err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&body)
		response.Body.Close()
		if response.StatusCode == http.StatusUnauthorized || body.Code != nil && reactionTokenExpired(*body.Code) {
			m.discardToken(cfg, secret, token)
			return nil, false, errors.New("飞书应用令牌失效")
		}
		if err == nil && body.Code != nil && reactionMessageRemoved(*body.Code) {
			return nil, true, nil
		}
		if response.StatusCode != http.StatusOK || err != nil || body.Code == nil || *body.Code != 0 || body.Data == nil {
			return nil, false, errors.New("无法核对飞书处理中表情")
		}
		for _, item := range body.Data.Items {
			if knownID != "" && item.ID == knownID {
				return []string{knownID}, false, nil
			}
			if item.Type.Emoji != processingEmoji {
				continue
			}
			if item.Operator.Type == "" || item.Operator.ID == "" {
				return nil, false, errors.New("飞书处理中表情缺少添加者标识")
			}
			if item.Operator.Type == "app" && item.Operator.ID == cfg.AppID {
				if !validOpaque(item.ID, 256) {
					return nil, false, errors.New("飞书处理中表情标识无效")
				}
				ids = append(ids, item.ID)
			}
		}
		if !body.Data.More {
			return ids, false, nil
		}
		if body.Data.Next == "" || cursors[body.Data.Next] {
			break
		}
		cursors[body.Data.Next] = true
		params.Set("page_token", body.Data.Next)
	}
	return nil, false, errors.New("无法完整核对飞书处理中表情")
}
