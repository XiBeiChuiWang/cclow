package feishu

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

const (
	maxFeishuImage = 10 << 20
	maxFeishuFile  = 30 << 20
)

type artifactReader interface {
	OpenFile(context.Context, string, string, string) (domain.File, io.ReadCloser, error)
}

func (m *Manager) prepareReplyArtifacts(ctx context.Context, cfg bindingConfig, secret, token string, d application.Delivery) (images []cardElement, files []replyPart, missing []string, retry string) {
	reader, available := m.files.(artifactReader)
	for _, file := range d.Artifacts {
		if !available || d.ConversationID == "" || file.Kind != "artifact" || file.Size < 1 || file.Size > maxFeishuFile ||
			file.Name == "" || len(file.Name) > 255 || strings.ContainsAny(file.Name, "/\\\r\n\x00") {
			missing = append(missing, file.Name)
			continue
		}
		if file.Size <= maxFeishuImage && isFeishuImage(file.MIME) {
			imageKey, retry := m.uploadReplyArtifact(ctx, cfg, secret, token, reader, d, file, "image")
			if retry != "" {
				return nil, nil, nil, retry
			}
			if imageKey != "" {
				images = append(images, cardElement{"tag": "img", "img_key": imageKey, "alt": plainText(file.Name), "preview": true})
				continue
			}
		}
		fileKey, retry := m.uploadReplyArtifact(ctx, cfg, secret, token, reader, d, file, "file")
		if retry != "" {
			return nil, nil, nil, retry
		}
		if fileKey == "" {
			missing = append(missing, file.Name)
			continue
		}
		content, _ := json.Marshal(map[string]string{"file_key": fileKey})
		files = append(files, replyPart{kind: "file", content: string(content)})
	}
	return images, files, missing, ""
}

func isFeishuImage(contentType string) bool {
	media, _, _ := mime.ParseMediaType(contentType)
	switch media {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/bmp", "image/x-icon", "image/tiff", "image/heic":
		return true
	default:
		return false
	}
}

// A rejected upload can fall back to a file or be reported as unavailable.
// Temporary failures can be retried before any reply has been sent.
func (m *Manager) uploadReplyArtifact(ctx context.Context, cfg bindingConfig, secret, token string, reader artifactReader, d application.Delivery, expected domain.File, kind string) (key, retry string) {
	meta, contents, err := reader.OpenFile(ctx, d.Tenant, d.ConversationID, expected.ID)
	if errors.Is(err, domain.ErrNotFound) {
		return "", ""
	}
	if err != nil {
		return "", "读取飞书回复附件失败"
	}
	defer contents.Close()
	if meta != expected {
		return "", ""
	}

	var payload bytes.Buffer
	form := multipart.NewWriter(&payload)
	var path string
	if kind == "image" {
		path = "/open-apis/im/v1/images"
		_ = form.WriteField("image_type", "message")
	} else {
		path = "/open-apis/im/v1/files"
		_ = form.WriteField("file_type", "stream")
		_ = form.WriteField("file_name", meta.Name)
	}
	part, err := form.CreateFormFile(kind, meta.Name)
	if err != nil {
		return "", "无法准备飞书回复附件"
	}
	size, err := io.Copy(part, io.LimitReader(contents, meta.Size+1))
	if err != nil {
		return "", "读取飞书回复附件失败"
	}
	if size != meta.Size {
		return "", ""
	}
	if err := form.Close(); err != nil {
		return "", "无法准备飞书回复附件"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.apiBase+path, &payload)
	if err != nil {
		return "", "无法准备飞书回复附件"
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", form.FormDataContentType())
	res, err := m.http.Do(req)
	if err != nil {
		return "", "飞书附件上传暂不可用"
	}
	defer res.Body.Close()
	var result struct {
		Code *int `json:"code"`
		Data struct {
			ImageKey string `json:"image_key"`
			FileKey  string `json:"file_key"`
		} `json:"data"`
	}
	err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&result)
	if res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
		return "", fmt.Sprintf("飞书附件上传暂不可用，HTTP %d", res.StatusCode)
	}
	if res.StatusCode == http.StatusUnauthorized || result.Code != nil && (*result.Code == 99991663 || *result.Code == 99991664 || *result.Code == 99991668) {
		m.discardToken(cfg, secret, token)
		return "", "飞书应用令牌失效"
	}
	if res.StatusCode >= 400 {
		return "", ""
	}
	if res.StatusCode != http.StatusOK || err != nil || result.Code == nil {
		return "", "飞书附件上传结果无法核实"
	}
	switch *result.Code {
	case 0:
		key = result.Data.FileKey
		if kind == "image" {
			key = result.Data.ImageKey
		}
		if validOpaque(key, 256) {
			return key, ""
		}
		return "", "飞书附件上传缺少资源凭证"
	case 99991400:
		return "", "飞书附件上传触发限流"
	default:
		return "", ""
	}
}
