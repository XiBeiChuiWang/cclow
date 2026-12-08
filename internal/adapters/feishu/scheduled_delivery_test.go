package feishu

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestScheduledDeliverySendsCardAndFilesToStoredRecipient(t *testing.T) {
	for _, tc := range []struct{ kind, id string }{{"chat_id", "oc_scheduled"}, {"open_id", "ou_scheduled"}} {
		t.Run(tc.kind, func(t *testing.T) {
			store := newScheduledDeliveryFixture(t)
			store.delivery.Target.RecipientType = tc.kind
			store.delivery.Target.RecipientID = tc.id
			store.delivery.Artifacts = []domain.File{
				{ID: "png-bytes", Name: "example.png", MIME: "image/png", Size: 9, Kind: "artifact"},
				{ID: "pdf-bytes", Name: "report.pdf", MIME: "application/pdf", Size: 9, Kind: "artifact"},
			}
			manager := scheduledTestManager(t, store, outgoingFiles{t: t, files: store.delivery.Artifacts}, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/open-apis/im/v1/images", "/open-apis/im/v1/files":
					kind, path, field, value := "image", "image", "image_type", "message"
					meta := store.delivery.Artifacts[0]
					if r.URL.Path == "/open-apis/im/v1/files" {
						kind, path, field, value = "file", "file-upload", "file_type", "stream"
						meta = store.delivery.Artifacts[1]
					}
					store.record(path)
					if r.FormValue(field) != value || kind == "file" && r.FormValue("file_name") != meta.Name {
						t.Error("upload metadata did not describe the artifact")
					}
					part, header, err := r.FormFile(kind)
					if err != nil {
						t.Errorf("missing multipart field %s: %v", kind, err)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					defer part.Close()
					contents, err := io.ReadAll(part)
					if err != nil || header.Filename != meta.Name || string(contents) != meta.ID {
						t.Errorf("wrong artifact uploaded: %q %q %v", header.Filename, contents, err)
					}
					if kind == "image" {
						io.WriteString(w, `{"code":0,"data":{"image_key":"img_scheduled"}}`)
					} else {
						io.WriteString(w, `{"code":0,"data":{"file_key":"file_scheduled"}}`)
					}
				case "/open-apis/im/v1/messages":
					message := readScheduledMessage(t, r, tc.kind, tc.id)
					store.recordMessage(message)
					switch message.Type {
					case "interactive":
						var card struct {
							Schema string
							Body   struct {
								Elements []struct {
									Tag, Content string
									ImageKey     string `json:"img_key"`
								}
							}
						}
						err := json.Unmarshal([]byte(message.Content), &card)
						elements := card.Body.Elements
						if err != nil || card.Schema != "2.0" || len(elements) != 2 || elements[0].Tag != "markdown" ||
							elements[0].Content != "Scheduled **report**" || elements[1].Tag != "img" || elements[1].ImageKey != "img_scheduled" {
							t.Errorf("unexpected card: %s (%v)", message.Content, err)
						}
					case "file":
						var file map[string]string
						if err := json.Unmarshal([]byte(message.Content), &file); err != nil || file["file_key"] != "file_scheduled" {
							t.Errorf("unexpected file message: %s (%v)", message.Content, err)
						}
					}
					io.WriteString(w, `{"code":0,"data":{"message_id":"om_scheduled"}}`)
				default:
					t.Errorf("scheduled delivery used unexpected URL %s", r.URL)
					w.WriteHeader(http.StatusNotFound)
				}
			})
			manager.deliveryBatch(context.Background())
			operations, uuids := store.recorded()
			if want := []string{"token", "image", "file-upload", "authorize", "interactive", "file"}; store.state != "sent" || !slices.Equal(operations, want) {
				t.Fatalf("scheduled delivery finished %q (%s), calls %v", store.state, store.detail, operations)
			}
			if len(uuids) != 2 || uuids[0] == uuids[1] {
				t.Errorf("each message needs its own UUID, got %v", uuids)
			}
		})
	}
}

func TestScheduledDeliveryRejectsUnavailableDestinationWithoutProviderCalls(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*scheduledDeliveryFixture)
	}{
		{"missing target", func(f *scheduledDeliveryFixture) { f.delivery.Target = nil }},
		{"mismatched binding", func(f *scheduledDeliveryFixture) { f.delivery.Target.BindingID = "other" }},
		{"invalid recipient type", func(f *scheduledDeliveryFixture) { f.delivery.Target.RecipientType = "user_id" }},
		{"invalid recipient ID", func(f *scheduledDeliveryFixture) { f.delivery.Target.RecipientID = "oc_unsafe\n" }},
		{"mismatched recipient ID", func(f *scheduledDeliveryFixture) { f.delivery.Target.RecipientID = "ou_mismatched" }},
		{"disabled tenant", func(f *scheduledDeliveryFixture) { f.projectDisabled = true }},
		{"disabled binding", func(f *scheduledDeliveryFixture) { f.bindings[0].Enabled = false }},
		{"missing binding", func(f *scheduledDeliveryFixture) { f.bindings = nil }},
		{"replaced app", func(f *scheduledDeliveryFixture) { f.bindings[0] = botResource("bot", "cli_replaced") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newScheduledDeliveryFixture(t)
			tc.edit(store)
			manager := scheduledTestManager(t, store, nil, func(w http.ResponseWriter, r *http.Request) {
				t.Errorf("attempted to contact the provider at %s", r.URL)
				w.WriteHeader(http.StatusNotFound)
			})
			manager.deliveryBatch(context.Background())
			operations, _ := store.recorded()
			if store.state != "failed" || len(operations) != 0 {
				t.Fatalf("invalid destination finished %q (%s), calls %v", store.state, store.detail, operations)
			}
		})
	}
}

func TestScheduledDeliveryDoesNotSendAfterAuthorizationFails(t *testing.T) {
	store := newScheduledDeliveryFixture(t)
	store.authorizeErr = errors.New("attempt no longer available")
	manager := scheduledTestManager(t, store, nil, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("message attempted without authorizing it: %s", r.URL)
		w.WriteHeader(http.StatusNotFound)
	})
	manager.deliveryBatch(context.Background())
	operations, _ := store.recorded()
	if want := []string{"token", "authorize"}; store.state != "retry" || !slices.Equal(operations, want) {
		t.Fatalf("unauthorized delivery finished %q (%s), calls %v", store.state, store.detail, operations)
	}
}

func TestScheduledDeliveryRetriesUploadFailureBeforeAuthorization(t *testing.T) {
	store := newScheduledDeliveryFixture(t)
	store.delivery.Artifacts = []domain.File{{ID: "pdf-bytes", Name: "report.pdf", MIME: "application/pdf", Size: 9, Kind: "artifact"}}
	manager := scheduledTestManager(t, store, outgoingFiles{t: t, files: store.delivery.Artifacts}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/open-apis/im/v1/files" {
			t.Errorf("contacted the provider at %s while the upload was unavailable", r.URL)
		}
		store.record("file-upload")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	manager.deliveryBatch(context.Background())
	operations, _ := store.recorded()
	if want := []string{"token", "file-upload"}; store.state != "retry" || !slices.Equal(operations, want) {
		t.Fatalf("unavailable upload finished %q (%s), calls %v", store.state, store.detail, operations)
	}
}

func TestScheduledDeliveryClassifiesProviderResponses(t *testing.T) {
	for _, tc := range []struct {
		name  string
		code  int
		body  string
		state string
	}{
		{"rejected recipient", 400, `{"code":230034}`, "failed"},
		{"provider rate limit", 400, `{"code":230020}`, "retry"},
		{"HTTP rate limit", 429, `{"code":99991400}`, "retry"},
		{"expired token", 401, `{"code":99991663}`, "retry"},
		{"provider expired token", 400, `{"code":99991663}`, "retry"},
		{"already being sent", 400, `{"code":230049}`, "unknown"},
		{"provider timeout", 408, ``, "unknown"},
		{"provider unavailable", 500, ``, "unknown"},
		{"missing receipt", 200, `{"code":0,"data":{}}`, "unknown"},
		{"malformed receipt", 200, `not JSON`, "unknown"},
		{"connection drops without receipt", 0, ``, "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newScheduledDeliveryFixture(t)
			manager := scheduledTestManager(t, store, nil, func(w http.ResponseWriter, r *http.Request) {
				message := readScheduledMessage(t, r, "chat_id", "oc_scheduled")
				if store.recordMessage(message) > 1 {
					io.WriteString(w, `{"code":0,"data":{"message_id":"om_retry"}}`)
					return
				}
				if tc.code == 0 {
					panic(http.ErrAbortHandler)
				}
				w.WriteHeader(tc.code)
				io.WriteString(w, tc.body)
			})
			manager.deliveryBatch(context.Background())
			_, uuids := store.recorded()
			if store.state != tc.state || len(uuids) != 1 {
				t.Fatalf("provider response finished %q (%s), called %d times", store.state, store.detail, len(uuids))
			}
			if tc.state == "retry" {
				manager.deliveryBatch(context.Background())
				operations, uuids := store.recorded()
				if store.state != "sent" || len(uuids) != 2 || uuids[0] != uuids[1] {
					t.Fatalf("retry finished %q (%s) with UUIDs %v", store.state, store.detail, uuids)
				}
				wantTokens := 1
				if tc.body == `{"code":99991663}` {
					wantTokens = 2
				}
				count := 0
				for _, operation := range operations {
					if operation == "token" {
						count++
					}
				}
				if count != wantTokens {
					t.Errorf("provider token requested %d times, want %d", count, wantTokens)
				}
			}
		})
	}
}

func TestScheduledDeliveryQuarantinesPartialSend(t *testing.T) {
	store := newScheduledDeliveryFixture(t)
	store.delivery.Artifacts = []domain.File{{ID: "pdf-bytes", Name: "report.pdf", MIME: "application/pdf", Size: 9, Kind: "artifact"}}
	manager := scheduledTestManager(t, store, outgoingFiles{t: t, files: store.delivery.Artifacts}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/open-apis/im/v1/files" {
			store.record("file-upload")
			io.WriteString(w, `{"code":0,"data":{"file_key":"file_scheduled"}}`)
			return
		}
		message := readScheduledMessage(t, r, "chat_id", "oc_scheduled")
		store.record(message.Type)
		if message.Type == "file" {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		io.WriteString(w, `{"code":0,"data":{"message_id":"om_scheduled"}}`)
	})
	manager.deliveryBatch(context.Background())
	operations, _ := store.recorded()
	if want := []string{"token", "file-upload", "authorize", "interactive", "file"}; store.state != "unknown" || !slices.Equal(operations, want) {
		t.Fatalf("partial delivery finished %q (%s), calls %v", store.state, store.detail, operations)
	}
}

type scheduledMessage struct {
	UUID     string          `json:"uuid"`
	Type     string          `json:"msg_type"`
	Content  string          `json:"content"`
	Receiver string          `json:"receive_id"`
	Thread   json.RawMessage `json:"reply_in_thread"`
}

func readScheduledMessage(t *testing.T, r *http.Request, recipientType, recipientID string) scheduledMessage {
	t.Helper()
	var message scheduledMessage
	err := json.NewDecoder(r.Body).Decode(&message)
	if err != nil || r.URL.Path != "/open-apis/im/v1/messages" || r.URL.Query().Get("receive_id_type") != recipientType || message.Receiver != recipientID || message.Thread != nil {
		t.Errorf("wrong proactive message: %s %+v %v", r.URL, message, err)
	}
	if id, err := hex.DecodeString(message.UUID); err != nil || len(id) != 16 {
		t.Errorf("invalid message UUID: %q", message.UUID)
	}
	return message
}

type scheduledDeliveryFixture struct {
	fixtureStore
	t               *testing.T
	delivery        application.Delivery
	projectDisabled bool
	authorizeErr    error
	attempt         int
	state, detail   string
	mu              sync.Mutex
	operations      []string
	uuids           []string
}

func newScheduledDeliveryFixture(t *testing.T) *scheduledDeliveryFixture {
	return &scheduledDeliveryFixture{
		t:            t,
		fixtureStore: fixtureStore{bindings: []domain.Resource{botResource("bot", "cli_original")}},
		delivery: application.Delivery{
			ID: "outbox-scheduled", Tenant: "project", BindingID: "bot", Kind: "scheduled", MessageID: "run_scheduled",
			ConversationID: "original-session", Text: "Scheduled **report**",
			Target: &domain.DeliveryTarget{BindingID: "bot", AppID: "cli_original", RecipientType: "chat_id", RecipientID: "oc_scheduled"},
		},
	}
}

func (f *scheduledDeliveryFixture) record(operation string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.operations = append(f.operations, operation)
}

func (f *scheduledDeliveryFixture) recordMessage(message scheduledMessage) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.operations = append(f.operations, message.Type)
	f.uuids = append(f.uuids, message.UUID)
	return len(f.uuids)
}

func (f *scheduledDeliveryFixture) recorded() ([]string, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.operations), slices.Clone(f.uuids)
}

func (f *scheduledDeliveryFixture) GetResource(ctx context.Context, tenant, kind, id string, version int64) (domain.Resource, error) {
	resource, err := f.fixtureStore.GetResource(ctx, tenant, kind, id, version)
	if kind == "tenant" && f.projectDisabled {
		resource.Enabled = false
	}
	return resource, err
}

func (f *scheduledDeliveryFixture) DeliverySource(context.Context, string, string, string) (string, string, error) {
	f.t.Error("scheduled delivery looked up an inbox event")
	return "", "", domain.ErrNotFound
}

func (f *scheduledDeliveryFixture) Deliveries(context.Context, int) ([]application.Delivery, error) {
	return []application.Delivery{f.delivery}, nil
}

func (f *scheduledDeliveryFixture) BeginDelivery(_ context.Context, id string) (int, error) {
	if id != f.delivery.ID {
		return 0, domain.ErrNotFound
	}
	f.attempt++
	return f.attempt, nil
}

func (f *scheduledDeliveryFixture) AuthorizeScheduledDelivery(_ context.Context, id string, attempt int) error {
	f.record("authorize")
	if id != f.delivery.ID || attempt != f.attempt {
		f.t.Errorf("wrong durable attempt authorized: %s %d", id, attempt)
		return domain.ErrConflict
	}
	return f.authorizeErr
}

func (f *scheduledDeliveryFixture) CompleteDelivery(_ context.Context, id string, attempt int, state, detail string) error {
	if id != f.delivery.ID || attempt != f.attempt {
		f.t.Errorf("wrong durable attempt completed: %s %d", id, attempt)
		return domain.ErrConflict
	}
	f.state, f.detail = state, detail
	return nil
}

func scheduledTestManager(t *testing.T, store *scheduledDeliveryFixture, files fileStore, provider http.HandlerFunc) *Manager {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("unexpected method %s for %s", r.Method, r.URL)
		}
		if r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal" {
			store.record("token")
			var auth map[string]string
			if err := json.NewDecoder(r.Body).Decode(&auth); err != nil || auth["app_id"] != "cli_original" || auth["app_secret"] != "fixture" {
				t.Errorf("used incorrect binding credentials: %v", err)
			}
			io.WriteString(w, `{"code":0,"tenant_access_token":"scheduled-token","expire":3600}`)
			return
		}
		if r.Header.Get("Authorization") != "Bearer scheduled-token" {
			t.Error("request did not use the binding's tenant token")
		}
		provider(w, r)
	}))
	t.Cleanup(s.Close)
	m := New(store, fixtureCredentials{}, files)
	m.apiBase = s.URL
	return m
}
