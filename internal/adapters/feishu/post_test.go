package feishu

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/adapters/localexec"
	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestRichPostPreservesTextAndOrderedImages(t *testing.T) {
	cases := []struct {
		name, post, text string
	}{
		{"flattened", `{"title":"报告","content":[[{"tag":"at","user_id":"@_user_1"},{"tag":"text","text":"图一说明"}],[{"tag":"img","image_key":"img_a"}],[{"tag":"a","text":"图二说明","href":"https://example.invalid"}],[{"tag":"img","image_key":"img_b"},{"tag":"img","image_key":"img_a"}]]}`, "报告\n图一说明\n图二说明"},
		{"language wrapper", `{"en_us":{"title":"alternative","content":[[{"tag":"text","text":"This is a translation"}]]},"zh_cn":{"title":"报告","content":[[{"tag":"at","user_id":"@_user_1"},{"tag":"text","text":"图一说明"}],[{"tag":"img","image_key":"img_a"}],[{"tag":"text","text":"图二说明"}],[{"tag":"img","image_key":"img_b"}]]}}`, "报告\n图一说明\n图二说明"},
		{"markdown", `{"title":"报告","content_v2":[[{"tag":"md","text":"**图一** ![width](img_a)\n**图二** ![width](img_b)"}]],"content":[[{"tag":"text","text":"presentation fallback"}],[{"tag":"img","image_key":"img_a"}]]}`, "报告\n**图一** ![width](img_a)\n**图二** ![width](img_b)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in, accepted, err := decodeInbox(eventWithContent(t, "post", tc.post), domain.Resource{Tenant: "project", ID: "bot", Version: 1}, bindingConfig{AppID: "cli_bot", GroupMode: "mention"}, "ou_bot")
			if err != nil || !accepted {
				t.Fatalf("post not accepted: %+v %v", in, err)
			}
			if in.Kind != "post" || in.Text != tc.text {
				t.Fatalf("unexpected post kind/text %q %q", in.Kind, in.Text)
			}
			var metadata struct {
				Attachments []struct {
					Kind string `json:"kind"`
					Key  string `json:"key"`
				} `json:"attachments"`
			}
			if err := json.Unmarshal([]byte(in.Payload), &metadata); err != nil {
				t.Fatal(err)
			}
			got := metadata.Attachments
			if len(got) != 2 || got[0].Kind != "image" || got[0].Key != "img_a" || got[1].Kind != "image" || got[1].Key != "img_b" {
				t.Fatalf("unexpected attachment metadata: %s", in.Payload)
			}
		})
	}
}

func TestCompactCommandPreservesOtherMentionAndAcceptsUnicodeWhitespace(t *testing.T) {
	in, accepted, err := decodeInbox(eventWithContent(t, "text", `{"text":"@_user_1 /compact　重点 @_user_10"}`), domain.Resource{Tenant: "project", ID: "bot"}, bindingConfig{AppID: "cli_bot", GroupMode: "mention", GroupOperators: []string{"ou_operator"}}, "ou_bot")
	if err != nil || !accepted || in.Text != "重点 @_user_10" || !strings.Contains(in.Payload, `"command":"/compact"`) {
		t.Fatalf("unexpected compact focus: %+v %v", in, err)
	}
}

func eventWithContent(t *testing.T, kind, content string) []byte {
	t.Helper()
	var event map[string]any
	raw := `{"schema":"2.0","header":{"app_id":"cli_bot","event_type":"im.message.receive_v1"},"event":{"sender":{"sender_type":"user","sender_id":{"open_id":"ou_operator"}},"message":{"message_id":"om_original","chat_id":"oc_group","chat_type":"group","thread_id":"omt_topic","mentions":[{"key":"@_user_1","id":{"open_id":"ou_bot"}},{"key":"@_user_10","id":{"open_id":"ou_other"}}]}}}`
	if err := json.Unmarshal([]byte(raw), &event); err != nil {
		t.Fatal(err)
	}
	message := event["event"].(map[string]any)["message"].(map[string]any)
	message["message_type"] = kind
	message["content"] = content
	result, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestRichPostSubmitsRemainingImagesAndExplicitlyReportsMissingAttachment(t *testing.T) {
	ctx := context.Background()
	store := &postFixture{fixtureStore: fixtureStore{bindings: []domain.Resource{botResource("bot", "cli_bot")}}}
	files := localexec.New(t.TempDir(), t.TempDir())
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			io.WriteString(w, `{"code":0,"tenant_access_token":"fixture-token","expire":3600}`)
		case "/open-apis/im/v1/messages/om_original/resources/img_missing":
			w.WriteHeader(http.StatusNotFound)
		case "/open-apis/im/v1/messages/om_original/resources/img_first", "/open-apis/im/v1/messages/om_original/resources/img_last":
			if r.URL.Query().Get("type") != "image" {
				t.Errorf("wrong resource type: %s", r.URL)
			}
			w.Header().Set("Content-Type", "image/png")
			w.Write([]byte("\x89PNG\r\n\x1a\n" + path.Base(r.URL.Path)))
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer provider.Close()
	m := New(store, fixtureCredentials{}, files)
	m.apiBase = provider.URL
	input, accepted, err := decodeInbox(eventWithContent(t, "post", `{"content":[[{"tag":"text","text":"对比两图"}],[{"tag":"img","image_key":"img_first"}],[{"tag":"img","image_key":"img_missing"}],[{"tag":"img","image_key":"img_last"}]]}`), store.bindings[0], bindingConfig{AppID: "cli_bot", GroupMode: "mention"}, "ou_bot")
	if err != nil || !accepted {
		t.Fatalf("decode rich post: %+v %v", input, err)
	}
	if err := m.processInbox(ctx, input); err != nil {
		t.Fatal(err)
	}
	submitted := store.input
	if submitted.Text != "对比两图\n[1 个附件无法读取。]" || len(submitted.Attachments) != 2 {
		t.Fatalf("unexpected submitted input: %+v", submitted)
	}
	for i, want := range []string{"img_first", "img_last"} {
		meta, body, err := files.OpenFile(ctx, "project", "conversation", submitted.Attachments[i].FileID)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(body)
		body.Close()
		if err != nil || meta.MIME != "image/png" || !strings.HasSuffix(string(data), want) {
			t.Errorf("attachment %d: %+v %q %v", i, meta, data, err)
		}
	}
}

type postFixture struct {
	fixtureStore
	input domain.Input
}

func (f *postFixture) GetResource(ctx context.Context, tenant, kind, id string, version int64) (domain.Resource, error) {
	if kind == "agent" {
		return domain.Resource{Tenant: tenant, Kind: kind, ID: id, Enabled: true}, nil
	}
	return f.fixtureStore.GetResource(ctx, tenant, kind, id, version)
}

func (*postFixture) ChannelConversation(context.Context, application.Inbox, string, bool) (domain.Conversation, error) {
	return domain.Conversation{ID: "conversation"}, nil
}

func (f *postFixture) Submit(_ context.Context, _ domain.Principal, _ string, input domain.Input, _, _ string, _ *domain.Origin) (domain.Run, error) {
	f.input = input
	return domain.Run{ID: "run"}, nil
}
