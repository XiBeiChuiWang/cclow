package mysql

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/adapters/localexec"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
	"gitlab.yosein.com/shawn/cclow/internal/runtime"
)

func TestWorkerCanFollowSkillContinuation(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	agent := configuredAgent(t, ctx, store, p.Tenant, domain.Policy{})
	config := domain.Agent{}
	check(t, json.Unmarshal(agent.Data, &config))
	config.Skills = []domain.Ref{{Scope: "project", ID: "fixture"}}
	agent.Data = storeJSON(t, config)
	_, err := store.PutResource(ctx, agent, agent.Version)
	check(t, err)
	_, err = store.PutResource(ctx, domain.Resource{Tenant: p.Tenant, ID: "fixture", Kind: "skill", Enabled: true,
		Data: storeJSON(t, domain.SkillConfig{Text: strings.Repeat("x", 3000) + "\nend of reference"})}, 0)
	check(t, err)
	run := submit(t, store, ctx, p, create(t, store, ctx, p, "skill-paging"), "read", "read the Skill")

	calls := 0
	worker := runtime.Worker{
		Store: store,
		Local: localexec.New(t.TempDir(), t.TempDir()),
		Model: modelFunc(func(_ context.Context, req domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
			calls++
			switch calls {
			case 1:
				return domain.ModelResponse{Calls: []domain.ToolCall{
					{ID: "skill-first", Name: "skill_fixture", Arguments: json.RawMessage(`{}`)},
				}}, nil
			case 2:
				text := req.Messages[len(req.Messages)-1].Text
				const marker = "[Read more with offset "
				start := strings.LastIndex(text, marker)
				var offset int64
				if start == -1 {
					t.Error("the model did not receive the Skill continuation offset")
					return domain.ModelResponse{Text: "missing continuation"}, nil
				}
				_, err := fmt.Sscanf(text[start:], "[Read more with offset %d]", &offset)
				if err != nil || offset <= 0 {
					t.Errorf("invalid continuation offset: %d (%v)", offset, err)
					return domain.ModelResponse{Text: "invalid continuation"}, nil
				}
				return domain.ModelResponse{Calls: []domain.ToolCall{
					{ID: "skill-second", Name: "skill_fixture", Arguments: json.RawMessage(fmt.Sprintf(`{"offset":%d}`, offset))},
				}}, nil
			default:
				if !strings.HasSuffix(req.Messages[len(req.Messages)-1].Text, "end of reference") {
					t.Error("the model did not receive the end of the Skill")
				}
				return domain.ModelResponse{Text: "read"}, nil
			}
		}),
	}
	check(t, worker.ProcessNext(ctx, "read-skill-pages"))
	done := requireRunStatus(t, ctx, store, p, run.ID, "succeeded")
	if calls != 3 || done.Result == nil || done.Result.Text != "read" {
		t.Fatalf("Skill pagination failed after %d model calls: %+v", calls, done.Result)
	}
}
