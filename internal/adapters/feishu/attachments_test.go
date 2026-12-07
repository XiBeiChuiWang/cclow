package feishu

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type outgoingFiles struct {
	fileStore
	t     *testing.T
	files []domain.File
}

func (f outgoingFiles) OpenFile(_ context.Context, tenant, conversation, id string) (domain.File, io.ReadCloser, error) {
	f.t.Helper()
	if tenant != "project" || conversation != "original-session" {
		f.t.Errorf("read file from the wrong namespace %s/%s", tenant, conversation)
		return domain.File{}, nil, domain.ErrNotFound
	}
	for _, file := range f.files {
		if file.ID == id {
			return file, io.NopCloser(strings.NewReader(file.ID)), nil
		}
	}
	return domain.File{}, nil, domain.ErrNotFound
}

func TestReplyDeliversPublishedArtifacts(t *testing.T) {
	image := domain.File{ID: "png-bytes", Name: "example.png", MIME: "image/png", Size: 9, Kind: "artifact"}
	pdf := domain.File{ID: "pdf-bytes", Name: "report.pdf", MIME: "application/pdf", Size: 9, Kind: "artifact"}
	delivery := application.Delivery{
		ID: "files-reply", Tenant: "project", ConversationID: "original-session", MessageID: "om_source",
		Text: "网页标题：**Example Domain**", Artifacts: []domain.File{image, pdf},
	}
	for _, tc := range []struct {
		name, wantState                      string
		imageStatus, fileStatus, replyStatus int
		wantRoutes                           []string
	}{
		{"inline screenshot and file", "sent", 200, 200, 200, []string{"image", "file", "interactive", "file reply"}},
		{"image rejected, native file fallback", "sent", 400, 200, 200, []string{"image", "file", "file", "interactive", "file reply", "file reply"}},
		{"permission denied, card reports missing files", "sent", 403, 403, 200, []string{"image", "file", "file", "interactive"}},
		{"transient upload failure before reply", "retry", 429, 200, 200, []string{"image"}},
		{"no replay after card is accepted", "unknown", 200, 200, 429, []string{"image", "file", "interactive", "file reply"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var routes []string
			authorized := false
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/open-apis/auth/v3/tenant_access_token/internal":
					fmt.Fprint(w, `{"code":0,"tenant_access_token":"fixture","expire":7200}`)
				case "/open-apis/im/v1/images", "/open-apis/im/v1/files":
					if authorized || r.Header.Get("Authorization") != "Bearer fixture" {
						t.Error("uploaded a resource after authorizing the reply or without the bot token")
					}
					if err := r.ParseMultipartForm(1024); err != nil {
						t.Errorf("invalid media upload: %v", err)
						w.WriteHeader(400)
						return
					}
					kind, status, expected := "image", tc.imageStatus, image
					if strings.HasSuffix(r.URL.Path, "/files") {
						kind, status, expected = "file", tc.fileStatus, pdf
						if r.FormValue("file_name") == image.Name {
							expected = image
						}
						if r.FormValue("file_type") != "stream" || r.FormValue("file_name") != expected.Name {
							t.Error("file upload has wrong name or type")
						}
					} else if r.FormValue("image_type") != "message" {
						t.Error("image upload must be usable in messages")
					}
					routes = append(routes, kind)
					part, header, err := r.FormFile(kind)
					if err != nil {
						t.Errorf("no multipart %s field: %v", kind, err)
					} else {
						defer part.Close()
						data, _ := io.ReadAll(part)
						if header.Filename != expected.Name || string(data) != expected.ID {
							t.Errorf("uploaded the wrong artifact %q %q", header.Filename, data)
						}
					}
					w.WriteHeader(status)
					if kind == "image" {
						fmt.Fprint(w, `{"code":0,"data":{"image_key":"img_example"}}`)
					} else {
						fmt.Fprintf(w, `{"code":0,"data":{"file_key":"file_%s"}}`, expected.ID)
					}
				case "/open-apis/im/v1/messages/om_source/reply":
					var request struct {
						Type, Content string
						Thread        bool `json:"reply_in_thread"`
					}
					var payload map[string]json.RawMessage
					if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
						t.Error(err)
					}
					if err := json.Unmarshal(payload["msg_type"], &request.Type); err != nil {
						t.Error(err)
					}
					if err := json.Unmarshal(payload["content"], &request.Content); err != nil {
						t.Error(err)
					}
					if err := json.Unmarshal(payload["reply_in_thread"], &request.Thread); err != nil || !request.Thread || !authorized {
						t.Error("message did not reply to the original thread after authorization")
					}
					switch request.Type {
					case "interactive":
						routes = append(routes, request.Type)
						var card struct {
							Schema string
							Body   struct {
								Elements []struct {
									Tag, Content string
									ImageKey     string `json:"img_key"`
									Preview      bool
								}
							}
						}
						if err := json.Unmarshal([]byte(request.Content), &card); err != nil || card.Schema != "2.0" {
							t.Errorf("invalid Feishu card: %v", err)
						}
						elements := card.Body.Elements
						if len(elements) == 0 || elements[0].Tag != "markdown" || !strings.Contains(elements[0].Content, delivery.Text) {
							t.Errorf("missing Markdown response: %+v", elements)
						}
						if tc.imageStatus == 200 && (len(elements) != 2 || elements[1].Tag != "img" || elements[1].ImageKey != "img_example" || !elements[1].Preview) {
							t.Errorf("missing the uploaded screenshot: %+v", elements)
						}
						if tc.fileStatus == 403 && (len(elements) == 0 || !strings.Contains(elements[0].Content, "飞书未能发送以下附件：example.png、report.pdf")) {
							t.Errorf("missing artifact warning: %+v", elements)
						}
					case "file":
						routes = append(routes, "file reply")
						var attachment map[string]string
						err := json.Unmarshal([]byte(request.Content), &attachment)
						if err != nil || (attachment["file_key"] != "file_pdf-bytes" && (tc.imageStatus == 200 || attachment["file_key"] != "file_png-bytes")) {
							t.Errorf("wrong file reply: %s", request.Content)
						}
						w.WriteHeader(tc.replyStatus)
					default:
						t.Errorf("unexpected message type %q", request.Type)
					}
					fmt.Fprint(w, `{"code":0,"data":{"message_id":"om_reply"}}`)
				default:
					t.Errorf("unexpected provider path %s", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			manager := New(nil, nil, outgoingFiles{t: t, files: delivery.Artifacts})
			manager.apiBase = server.URL
			state, detail := manager.reply(context.Background(), bindingConfig{AppID: "cli_fixture"}, "secret", delivery, true, func() error {
				authorized = true
				return nil
			})
			if state != tc.wantState || !slices.Equal(routes, tc.wantRoutes) || authorized != (tc.wantState != "retry") {
				t.Fatalf("reply finished %q (%s), authorized=%t, routes=%v", state, detail, authorized, routes)
			}
			if tc.fileStatus == 403 && !strings.Contains(detail, "部分附件未能发送") {
				t.Fatalf("missing partial delivery diagnostic: %s", detail)
			}
		})
	}
}

func TestCardReplyAccountsForDoubleJSONEncoding(t *testing.T) {
	text := strings.Repeat("<>&\\\t中", 10000)
	var joined strings.Builder
	for _, part := range cardReplies(text, nil) {
		payload, err := json.Marshal(map[string]any{"msg_type": part.kind, "content": part.content, "uuid": strings.Repeat("1", 32), "reply_in_thread": true})
		if err != nil || len(payload) > 30000 {
			t.Fatalf("reply uses %d bytes, err=%v", len(payload), err)
		}
		var card struct {
			Body struct {
				Elements []struct{ Content string }
			}
		}
		if err := json.Unmarshal([]byte(part.content), &card); err != nil || len(card.Body.Elements) != 1 {
			t.Fatalf("invalid split card: %v", err)
		}
		joined.WriteString(card.Body.Elements[0].Content)
	}
	if joined.String() != text {
		t.Fatal("card replies lost text")
	}
}
