package delivery_test

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/delivery"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"github.com/XiBeiChuiWang/cclow/internal/testutil"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestFeishuReplyTokenCachePartIdentityAndRefresh(t *testing.T) {
	t.Setenv("FS_APP_SECRET", "dedicated-secret")
	var tokens int
	var uuids []string
	var texts []string
	expired := false
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal" {
			tokens++
			var args map[string]string
			json.NewDecoder(r.Body).Decode(&args)
			if args["app_id"] != "app" || args["app_secret"] != "dedicated-secret" {
				t.Error("wrong app secret", args["app_id"])
			}
			json.NewEncoder(w).Encode(map[string]any{"code": 0, "tenant_access_token": "token", "expire": 7200})
			return
		}
		if r.URL.Path != "/open-apis/im/v1/messages/om_origin/reply" || r.Header.Get("Authorization") != "Bearer token" {
			t.Error("wrong reply routing", r.URL.Path)
		}
		var body struct {
			Content       string `json:"content"`
			MsgType       string `json:"msg_type"`
			UUID          string `json:"uuid"`
			ReplyInThread bool   `json:"reply_in_thread"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		var inner struct {
			Text string `json:"text"`
		}
		if json.Unmarshal([]byte(body.Content), &inner) != nil || body.MsgType != "text" || !body.ReplyInThread {
			t.Error("wrong content/thread", body)
		}
		uuids = append(uuids, body.UUID)
		texts = append(texts, inner.Text)
		if expired {
			expired = false
			json.NewEncoder(w).Encode(map[string]any{"code": 99991663})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]string{"message_id": "om_reply"}})
	}))
	defer host.Close()
	s := delivery.NewSender(nil)
	claim := core.DeliveryClaim{Delivery: core.Delivery{ID: "delivery", TenantID: "tenant", EventID: "evt", Part: 0}, Target: core.DeliveryTarget{Kind: "feishu", Feishu: &core.FeishuConfig{AppID: "app", AppSecretEnv: "FS_APP_SECRET", APIBase: host.URL}, Reply: &core.FeishuReply{ChatID: "chat", MessageID: "om_origin", ThreadID: "topic"}}, Text: "中文 reply"}
	for i := 0; i < 2; i++ {
		out, e := s.Send(context.Background(), claim)
		if e != nil || out.Status != "delivered" || out.RemoteID != "om_reply" {
			t.Fatal(out, e)
		}
	}
	if tokens != 1 || uuids[0] == "" || uuids[0] != uuids[1] || texts[0] != "中文 reply" {
		t.Fatal("token not cached or retries changed part", tokens, uuids, texts)
	}
	claim.Part = 1
	expired = true
	out, e := s.Send(context.Background(), claim)
	if e != nil || out.Status != "retry" {
		t.Fatal("expired token did not schedule refresh", out, e)
	}
	out, e = s.Send(context.Background(), claim)
	if e != nil || out.Status != "delivered" || tokens != 2 || uuids[2] != uuids[3] || uuids[0] == uuids[2] {
		t.Fatal(out, e, tokens, uuids)
	}
	if strings.Contains(out.RemoteID, "secret") {
		t.Fatal("secret escaped")
	}
}

func TestFeishuMultipartPartialFailureResumesAfterStoreReopen(t *testing.T) {
	t.Setenv("FS_APP_SECRET", "secret")
	var mu sync.Mutex
	var uuids, texts []string
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "tenant_access_token") {
			w.Write([]byte(`{"code":0,"tenant_access_token":"token","expire":7200}`))
			return
		}
		var body struct {
			Content string `json:"content"`
			UUID    string `json:"uuid"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		var content struct {
			Text string `json:"text"`
		}
		json.Unmarshal([]byte(body.Content), &content)
		mu.Lock()
		uuids = append(uuids, body.UUID)
		texts = append(texts, content.Text)
		n := len(uuids)
		mu.Unlock()
		if n == 2 {
			w.WriteHeader(503)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]string{"message_id": "reply-" + strconv.Itoa(n)}})
	}))
	defer host.Close()
	ctx := context.Background()
	dsn := testutil.MySQLDSN(t)
	s, e := storemysql.Open(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	p := core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "app"}
	conv, _, e := s.CreateConversation(ctx, p, core.CreateConversation{AgentID: "agent", BindingID: "binding"}, "c")
	if e != nil {
		t.Fatal(e)
	}
	cfg := core.AgentConfig{TenantID: "a", AgentID: "agent", BindingID: "binding", BindingKind: "feishu", MaxAttempts: 2, MaxSteps: 3, Feishu: &core.FeishuConfig{AppID: "app", AppSecretEnv: "FS_APP_SECRET", APIBase: host.URL, DefaultChatID: "chat"}}
	_, _, e = s.SubmitRun(ctx, p, conv.ID, core.CreateRun{SourceRequestID: "long", Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "q"}}}}, "run", cfg)
	if e != nil {
		t.Fatal(e)
	}
	claim, e := s.Claim(ctx, "agent", time.Second)
	if e != nil {
		t.Fatal(e)
	}
	s.Admit(ctx, claim.Lease)
	attempt, e := s.StartAttempt(ctx, claim.Lease, core.ModelRequest{})
	if e != nil {
		t.Fatal(e)
	}
	original := strings.Repeat("中", 6000)
	if e = s.CommitResponse(ctx, claim.Lease, attempt, core.ModelResponse{Text: original, FinishReason: "stop"}); e != nil {
		t.Fatal(e)
	}
	first := delivery.NewWorker(s, delivery.NewSender(nil), delivery.Options{PollInterval: 10 * time.Millisecond})
	first.Start(ctx)
	defer first.Close(ctx)
	var d core.Delivery
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		page, e := s.ListDeliveries(ctx, "a", core.ListOptions{})
		if e != nil || len(page.Items) != 1 {
			t.Fatal(page, e)
		}
		d = page.Items[0]
		if d.Part == 1 && d.Status == "pending" && d.Failures == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if d.Part != 1 || d.Failures != 1 {
		t.Fatal("partial send was not persisted", d)
	}
	first.Close(ctx)
	reopened, e := storemysql.Open(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	second := delivery.NewWorker(reopened, delivery.NewSender(nil), delivery.Options{PollInterval: 10 * time.Millisecond})
	second.Start(ctx)
	defer second.Close(ctx)
	deadline = time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		d, e = reopened.GetDelivery(ctx, "a", d.ID)
		if e != nil {
			t.Fatal(e)
		}
		if d.Status == "delivered" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if d.Status != "delivered" || d.Part != 2 {
		t.Fatal("multipart restart failed", d)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(uuids) != 3 || uuids[1] != uuids[2] || uuids[0] == uuids[1] || texts[0]+texts[2] != original || len(texts[0]) > 10000 || len(texts[2]) > 10000 {
		t.Fatal("part identity/order/content changed", uuids)
	}
}

func TestFeishuMalformedSuccessIsRetriedWithStableIdentity(t *testing.T) {
	t.Setenv("FS_APP_SECRET", "secret")
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "tenant_access_token") {
			w.Write([]byte(`{"code":0,"tenant_access_token":"token","expire":7200}`))
			return
		}
		w.Write([]byte(`{"code":0}`))
	}))
	defer host.Close()
	claim := core.DeliveryClaim{Delivery: core.Delivery{TenantID: "a", EventID: "evt"}, Target: core.DeliveryTarget{Kind: "feishu", Feishu: &core.FeishuConfig{AppID: "app", AppSecretEnv: "FS_APP_SECRET", APIBase: host.URL}, Reply: &core.FeishuReply{ChatID: "chat", MessageID: "origin"}}, Text: "answer"}
	out, e := delivery.NewSender(nil).Send(context.Background(), claim)
	if e != nil || out.Status != "retry" {
		t.Fatal("ambiguous successful response was treated as permanent failure", out, e)
	}
}
