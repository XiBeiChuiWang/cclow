package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"gitlab.yosein.com/shawn/cclow/internal/adapters/model"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type modelProbeResult struct {
	OK         bool   `json:"ok"`
	ElapsedMS  int64  `json:"elapsed_ms"`
	Code       string `json:"code,omitempty"`
	Message    string `json:"message,omitempty"`
	HTTPStatus int    `json:"http_status,omitempty"`
}

func (a *API) modelProbe(ctx context.Context, c *app.RequestContext) error {
	var body struct {
		Tenant  string              `json:"tenant_id"`
		ID      string              `json:"id"`
		Version int64               `json:"version"`
		Config  *domain.ModelConfig `json:"config"`
		APIKey  string              `json:"api_key"`
	}
	if !decode(c, &body) {
		return nil
	}
	if body.Tenant != "" && !resourceID.MatchString(body.Tenant) ||
		body.ID != "" && !resourceID.MatchString(body.ID) ||
		body.Version < 0 || (body.Config == nil || body.Version > 0) && body.ID == "" ||
		len(body.APIKey) > 64<<10 || strings.ContainsAny(body.APIKey, "\r\n\x00") ||
		body.Config == nil && body.APIKey != "" {
		return domain.ErrInvalid
	}
	var saved domain.Resource
	var current domain.ModelConfig
	if body.Config == nil || body.Version > 0 {
		var err error
		saved, err = a.Store.GetResource(ctx, body.Tenant, "model", body.ID, 0)
		if err != nil {
			return err
		}
		if body.Version > 0 && saved.Version != body.Version {
			return domain.ErrConflict
		}
		if json.Unmarshal(saved.Data, &current) != nil {
			return domain.ErrInvalid
		}
	}

	config := current
	if body.Config != nil {
		config = *body.Config
	}
	if err := validateModelConfig(config); err != nil {
		return err
	}

	key := strings.TrimSpace(body.APIKey)
	if config.Provider != "demo" && key == "" && current.Secret != "" {
		// A draft may reuse a stored key only for the exact saved destination.
		if config.Endpoint != current.Endpoint || config.Provider != current.Provider {
			c.JSON(http.StatusOK, modelProbeResult{Code: "credential_required", Message: "服务地址或供应商已更改，请填写要用于本次测试的 API Key。"})
			return nil
		}
		if a.Secrets == nil {
			return invalid("credential configuration unavailable")
		}
		var err error
		key, err = a.Secrets.SecretForResource(ctx, saved, current.Secret)
		if err != nil {
			c.JSON(http.StatusOK, modelProbeResult{Code: "credential_unavailable", Message: "无法读取已保存的 API Key。"})
			return nil
		}
	}
	start := time.Now()
	_, err := a.generateConnectivitySample(ctx, config, key)
	result := diagnoseModelProbe(err)
	result.ElapsedMS = time.Since(start).Milliseconds()
	c.JSON(http.StatusOK, result)
	return nil
}

func (a *API) generateConnectivitySample(ctx context.Context, cfg domain.ModelConfig, key string) (domain.ModelResponse, error) {
	if a.Model == nil {
		return domain.ModelResponse{}, errors.New("model provider unavailable")
	}
	probe, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return a.Model.Generate(probe, domain.ModelRequest{
		Config:     cfg,
		Credential: key,
		MaxOutput:  512,
		Messages:   []domain.Message{{Role: "user", Text: "Reply with OK."}},
	}, func(string) {})
}

func diagnoseModelProbe(err error) modelProbeResult {
	if err == nil {
		return modelProbeResult{OK: true}
	}
	var provider *model.Error
	if errors.Is(err, context.DeadlineExceeded) {
		return modelProbeResult{Code: "timeout", Message: "模型调用超时，请检查cclow 到模型服务的网络及服务响应速度。"}
	}
	if errors.As(err, &provider) {
		result := modelProbeResult{HTTPStatus: provider.Status}
		switch {
		case provider.Code == "transport_error":
			result.Code, result.Message = "transport_error", "cclow 无法连接模型服务，请检查地址、网络或代理。"
		case provider.Status == http.StatusUnauthorized || provider.Status == http.StatusForbidden:
			result.Code, result.Message = "authentication", "模型服务拒绝了认证，请检查 API Key 和模型权限。"
		case provider.Status == http.StatusNotFound || provider.Code == "model_not_found":
			result.Code, result.Message = "model_not_found", "找不到该模型或 Responses 接口，请检查模型 ID 和 API Base URL。"
		case provider.Status == http.StatusTooManyRequests:
			result.Code, result.Message = "rate_limited", "模型服务拒绝了请求，请检查额度或限流。"
		case provider.Code == "invalid_response" || provider.Code == "incomplete_stream":
			result.Code, result.Message = "invalid_response", "模型服务返回的响应无法读取，请检查 Responses API 兼容性。"
		default:
			result.Code, result.Message = "provider_error", "模型服务未完成测试请求。"
		}
		return result
	}
	return modelProbeResult{Code: "provider_error", Message: "模型测试未完成。"}
}
