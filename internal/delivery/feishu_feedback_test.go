package delivery_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/delivery"
)

func TestFeishuReceiptReactsWithoutSendingAnotherMessage(t *testing.T) {
	t.Setenv("FS_APP_SECRET", "secret")
	reactions, replies := 0, 0
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			w.Write([]byte(`{"code":0,"tenant_access_token":"token","expire":7200}`))
		case "/open-apis/im/v1/messages/om_origin/reactions":
			reactions++
			var body struct {
				ReactionType struct {
					Emoji string `json:"emoji_type"`
				} `json:"reaction_type"`
			}
			if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer token" || json.NewDecoder(r.Body).Decode(&body) != nil || body.ReactionType.Emoji != "Typing" {
				t.Error("invalid reaction request")
			}
			w.Write([]byte(`{"code":0,"data":{"reaction_id":"reaction-1"}}`))
		default:
			replies++
			w.Write([]byte(`{"code":0,"data":{"message_id":"reply-1"}}`))
		}
	}))
	defer host.Close()
	claim := feedbackClaim(host.URL)
	out, err := delivery.NewSender(nil).Send(context.Background(), claim)
	if err != nil || out.Status != "delivered" || reactions != 1 || replies != 0 {
		t.Fatalf("expected immediate reaction, got %+v err=%v reactions=%d replies=%d", out, err, reactions, replies)
	}
}

func feedbackClaim(base string) core.DeliveryClaim {
	return core.DeliveryClaim{Delivery: core.Delivery{ID: "receipt", TenantID: "a", RunID: "run", EventID: "receipt-event", EventType: "channel.feishu.received"}, Target: core.DeliveryTarget{Kind: "feishu", Feishu: &core.FeishuConfig{APIBase: base, AppID: "app", AppSecretEnv: "FS_APP_SECRET"}, Reply: &core.FeishuReply{ChatID: "chat", MessageID: "om_origin", ThreadID: "topic"}}, Text: "收到，正在处理…"}
}

func TestFeishuReceiptPermissionFallbackKeepsReplyIdentityAndThread(t *testing.T) {
	t.Setenv("FS_APP_SECRET", "secret")
	var uuids []string
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal" {
			w.Write([]byte(`{"code":0,"tenant_access_token":"token","expire":7200}`))
			return
		}
		if r.URL.Path == "/open-apis/im/v1/messages/om_origin/reactions" {
			w.WriteHeader(403)
			w.Write([]byte(`{"code":99991672}`))
			return
		}
		if r.URL.Path != "/open-apis/im/v1/messages/om_origin/reply" {
			t.Error(r.URL.Path)
		}
		var body struct {
			Content string `json:"content"`
			UUID    string `json:"uuid"`
			Thread  bool   `json:"reply_in_thread"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || !body.Thread || body.Content != `{"text":"收到，正在处理…"}` {
			t.Errorf("wrong fallback: %+v", body)
		}
		uuids = append(uuids, body.UUID)
		w.Write([]byte(`{"code":0,"data":{"message_id":"ack-message"}}`))
	}))
	defer host.Close()
	sender := delivery.NewSender(nil)
	for range 2 {
		out, err := sender.Send(context.Background(), feedbackClaim(host.URL))
		if err != nil || out.Status != "delivered" || out.FeishuFeedback == nil || out.FeishuFeedback.ReactionID != "" || out.FeishuFeedback.Uncertain {
			t.Fatal(out, err)
		}
	}
	if len(uuids) != 2 || uuids[0] == "" || uuids[0] != uuids[1] {
		t.Fatal("unstable fallback identity", uuids)
	}
}

func TestFeishuFeedbackCleanupAndUncertainRecovery(t *testing.T) {
	for _, uncertain := range []bool{false, true} {
		t.Run(map[bool]string{false: "known", true: "uncertain"}[uncertain], func(t *testing.T) {
			t.Setenv("FS_APP_SECRET", "secret")
			deletes, lists := 0, 0
			host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal" {
					w.Write([]byte(`{"code":0,"tenant_access_token":"token","expire":7200}`))
					return
				}
				if r.Method == "GET" {
					lists++
					if r.URL.Query().Get("reaction_type") != "Typing" {
						t.Error("missing emoji filter")
					}
					w.Write([]byte(`{"code":0,"data":{"items":[{"reaction_id":"human","operator":{"operator_type":"user","operator_id":"u"},"reaction_type":{"emoji_type":"Typing"}},{"reaction_id":"other-app","operator":{"operator_type":"app","operator_id":"other"},"reaction_type":{"emoji_type":"Typing"}},{"reaction_id":"owned","operator":{"operator_type":"app","operator_id":"app"},"reaction_type":{"emoji_type":"Typing"}}],"has_more":false}}`))
					return
				}
				if r.Method != "DELETE" || r.URL.Path != "/open-apis/im/v1/messages/om_origin/reactions/owned" {
					t.Error("cleanup deleted wrong reaction", r.Method, r.URL.Path)
				}
				deletes++
				w.Write([]byte(`{"code":0,"data":{"reaction_id":"owned"}}`))
			}))
			defer host.Close()
			claim := feedbackClaim(host.URL)
			claim.EventType = "channel.feishu.feedback_finished"
			claim.FeishuFeedback = &core.FeishuFeedbackState{ReactionID: "owned"}
			if uncertain {
				claim.FeishuFeedback = &core.FeishuFeedbackState{Uncertain: true}
			}
			out, err := delivery.NewSender(nil).Send(context.Background(), claim)
			if err != nil || out.Status != "delivered" || deletes != 1 || (uncertain && lists != 1) {
				t.Fatal(out, err, deletes, lists)
			}
		})
	}
}

func TestFeishuReceiptTransientFailureDoesNotSendFallback(t *testing.T) {
	t.Setenv("FS_APP_SECRET", "secret")
	replies := 0
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal" {
			w.Write([]byte(`{"code":0,"tenant_access_token":"token","expire":7200}`))
			return
		}
		if r.URL.Path == "/open-apis/im/v1/messages/om_origin/reactions" {
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(429)
			w.Write([]byte(`{"code":99991400}`))
			return
		}
		replies++
		w.Write([]byte(`{"code":0,"data":{"message_id":"unwanted"}}`))
	}))
	defer host.Close()
	out, err := delivery.NewSender(nil).Send(context.Background(), feedbackClaim(host.URL))
	if err != nil || out.Status != "retry" || replies != 0 || out.FeishuFeedback == nil || !out.FeishuFeedback.Uncertain {
		t.Fatal(out, err, replies)
	}
}

func TestFeishuFeedbackMalformedSuccessAndAlreadyRemoved(t *testing.T) {
	for _, cleanup := range []bool{false, true} {
		t.Run(map[bool]string{false: "unconfirmed_create", true: "already_removed"}[cleanup], func(t *testing.T) {
			t.Setenv("FS_APP_SECRET", "secret")
			host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal" {
					w.Write([]byte(`{"code":0,"tenant_access_token":"token","expire":7200}`))
					return
				}
				if cleanup {
					w.WriteHeader(400)
					w.Write([]byte(`{"code":231011}`))
					return
				}
				w.Write([]byte(`{"unknown":true}`))
			}))
			defer host.Close()
			claim := feedbackClaim(host.URL)
			if cleanup {
				claim.EventType = "channel.feishu.feedback_finished"
				claim.FeishuFeedback = &core.FeishuFeedbackState{ReactionID: "gone"}
			}
			out, err := delivery.NewSender(nil).Send(context.Background(), claim)
			if cleanup {
				if err != nil || out.Status != "delivered" {
					t.Fatal(out, err)
				}
			} else if err != nil || out.Status != "retry" || out.FeishuFeedback == nil || !out.FeishuFeedback.Uncertain {
				t.Fatal("unconfirmed reaction cannot be recovered", out, err)
			}
		})
	}
}

func TestFeishuExpiredReceiptIsNotSent(t *testing.T) {
	calls := 0
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(500) }))
	defer host.Close()
	claim := feedbackClaim(host.URL)
	claim.CreatedAt = time.Now().Add(-31 * time.Second)
	out, err := delivery.NewSender(nil).Send(context.Background(), claim)
	if err != nil || out.Status != "delivered" || calls != 0 {
		t.Fatal(out, err, calls)
	}
}

func TestFeishuReceiptRefreshesExpiredToken(t *testing.T) {
	t.Setenv("FS_APP_SECRET", "secret")
	tokens := 0
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal" {
			tokens++
			json.NewEncoder(w).Encode(map[string]any{"code": 0, "tenant_access_token": fmt.Sprint("token-", tokens), "expire": 7200})
			return
		}
		if r.Header.Get("Authorization") == "Bearer token-1" {
			w.Write([]byte(`{"code":99991663}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer token-2" {
			t.Error("token was not refreshed")
		}
		w.Write([]byte(`{"code":0,"data":{"reaction_id":"reaction"}}`))
	}))
	defer host.Close()
	sender := delivery.NewSender(nil)
	claim := feedbackClaim(host.URL)
	out, err := sender.Send(context.Background(), claim)
	if err != nil || out.Status != "retry" {
		t.Fatal(out, err)
	}
	out, err = sender.Send(context.Background(), claim)
	if err != nil || out.Status != "delivered" || tokens != 2 {
		t.Fatal(out, err, tokens)
	}
}

func TestFeishuFeedbackRecoveryRequiresCompleteListResponse(t *testing.T) {
	t.Setenv("FS_APP_SECRET", "secret")
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal" {
			w.Write([]byte(`{"code":0,"tenant_access_token":"token","expire":7200}`))
			return
		}
		if body, _ := io.ReadAll(r.Body); len(body) != 0 {
			t.Error("GET/DELETE should have an empty request body")
		}
		w.Write([]byte(`{"code":0,"data":{}}`))
	}))
	defer host.Close()
	claim := feedbackClaim(host.URL)
	claim.EventType = "channel.feishu.feedback_finished"
	claim.FeishuFeedback = &core.FeishuFeedbackState{Uncertain: true}
	out, err := delivery.NewSender(nil).Send(context.Background(), claim)
	if err != nil || out.Status != "retry" || out.FeishuFeedback == nil || !out.FeishuFeedback.Uncertain {
		t.Fatal("incomplete list cleared uncertain reaction", out, err)
	}
}
