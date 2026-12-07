package feishu

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/application"
)

func TestCLIAuthMessagesUsePrivateRecipientAndNeverReplyInGroup(t *testing.T) {
	m := New(nil, nil, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "tenant_access_token") {
			fmt.Fprint(w, `{"code":0,"tenant_access_token":"fixture","expire":7200}`)
			return
		}
		var payload map[string]string
		err := json.NewDecoder(r.Body).Decode(&payload)
		if err != nil || r.URL.Path != "/open-apis/im/v1/messages" || r.URL.Query().Get("receive_id_type") != "open_id" ||
			payload["receive_id"] != "ou_sender" || payload["msg_type"] != "interactive" {
			t.Errorf("consent was not directed privately to the sender")
		}
		fmt.Fprint(w, `{"code":0}`)
	}))
	defer server.Close()
	m.apiBase = server.URL
	if err := m.sendCLIAuthNotice(context.Background(), bindingConfig{AppID: "cli_fixture"}, "fixture", "ou_sender", "", "run", application.CLIAuthNotice{Text: "授权链接", URL: "https://github.com/login/device", Code: "ABCD-EFGH"}); err != nil {
		t.Fatal(err)
	}
}

func TestCLIAuthReplyContainsClickableLinkAndCode(t *testing.T) {
	m := New(nil, nil, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "tenant_access_token") {
			fmt.Fprint(w, `{"code":0,"tenant_access_token":"fixture","expire":7200}`)
			return
		}
		var payload struct {
			Type      string `json:"msg_type"`
			Content   string `json:"content"`
			Recipient string `json:"receive_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		var content struct {
			Schema string
			Body   struct {
				Elements []struct {
					Tag       string
					Content   string
					Behaviors []map[string]string
				}
			}
		}
		if err := json.Unmarshal([]byte(payload.Content), &content); err != nil {
			t.Error(err)
		}
		elements := content.Body.Elements
		if r.URL.Path != "/open-apis/im/v1/messages/om_source/reply" || payload.Type != "interactive" ||
			payload.Recipient != "" || content.Schema != "2.0" || len(elements) != 3 ||
			elements[1].Tag != "markdown" || !strings.Contains(elements[1].Content, "ABCD-EFGH") ||
			elements[2].Tag != "button" || len(elements[2].Behaviors) != 1 ||
			elements[2].Behaviors[0]["type"] != "open_url" ||
			elements[2].Behaviors[0]["default_url"] != "https://github.com/login/device" {
			t.Error("the original private message did not get a clickable authorization link and code")
		}
		fmt.Fprint(w, `{"code":0}`)
	}))
	defer server.Close()
	m.apiBase = server.URL
	notice := application.CLIAuthNotice{Text: "GitHub 授权", URL: "https://github.com/login/device", Code: "ABCD-EFGH"}
	if err := m.sendCLIAuthNotice(context.Background(), bindingConfig{AppID: "cli_fixture"}, "fixture", "ou_sender", "om_source", "run", notice); err != nil {
		t.Fatal(err)
	}
}

func TestPersonalCLIUsesUserIdentity(t *testing.T) {
	f := PersonalCLI{}
	got, err := f.Arguments([]string{"docs", "+fetch", "--as", "user"})
	if err != nil || !slices.Equal(got, []string{"docs", "+fetch", "--as", "user"}) {
		t.Fatalf("wrong args %v %v", got, err)
	}
	for _, args := range [][]string{{"docs", "+fetch", "--as=bot"}, {"docs", "+fetch", "--profile", "other"}, {"auth", "status"}} {
		if _, err := f.Arguments(args); err == nil {
			t.Fatalf("accepted unauthorized args %v", args)
		}
	}
}
