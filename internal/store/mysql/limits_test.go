package mysql_test

import (
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"sync"
	"testing"
	"time"
)

func TestSharedGlobalAndTenantRunLimits(t *testing.T) {
	s, _ := setup(t)
	limits := core.DefaultRuntimeLimits()
	limits.MaxActiveRuns = 2
	limits.MaxQueuedRuns = 20
	s.SetRuntimeLimits(limits)
	for _, tenant := range []string{"a", "b", "c"} {
		p := principal(tenant)
		_, _, e := s.MutateResource(ctx, p, core.ResourceMutation{Kind: "tenant", ID: tenant, Body: []byte(`{"enabled":true,"limits":{"max_active_runs":1}}`), Key: "tenant"})
		if e != nil {
			t.Fatal(e)
		}
		count := 7
		if tenant == "a" {
			count = 6
		}
		for i := 0; i < count; i++ {
			c := conversation(t, s, tenant, core.NewID("context"))
			submit(t, s, c, "work", core.NewID("source"))
		}
	}
	var wg sync.WaitGroup
	claimed := make(chan *core.ClaimedRun, 8)
	for i := 0; i < 8; i++ {
		wg.Go(func() {
			c, e := s.Claim(ctx, core.NewID("worker"), time.Second)
			if e != nil {
				t.Error(e)
			}
			claimed <- c
		})
	}
	wg.Wait()
	close(claimed)
	all := []*core.ClaimedRun{}
	tenants := map[string]bool{}
	for c := range claimed {
		if c != nil {
			all = append(all, c)
			if tenants[c.Run.TenantID] {
				t.Fatal("tenant active ceiling exceeded")
			}
			tenants[c.Run.TenantID] = true
		}
	}
	if len(all) != 2 {
		t.Fatal("shared global ceiling not enforced", len(all))
	}
	s.Finish(ctx, all[0].Lease, "canceled", nil)
	if c, e := s.Claim(ctx, "released", time.Second); e != nil || c == nil {
		t.Fatal("capacity not released", c, e)
	}
}
func TestQueueLimitReplaysAcceptedRequestButRejectsNewRun(t *testing.T) {
	s, _ := setup(t)
	limits := core.DefaultRuntimeLimits()
	limits.MaxQueuedRuns = 1
	s.SetRuntimeLimits(limits)
	c := conversation(t, s, "a", "")
	first := submit(t, s, c, "one", "first")
	again, dup, e := s.SubmitRun(ctx, principal("a"), c.ID, core.CreateRun{SourceRequestID: "first", Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "one"}}}}, "first", cfg("a"))
	if e != nil || !dup || again.ID != first.ID {
		t.Fatal(again, e)
	}
	if _, _, e = s.SubmitRun(ctx, principal("a"), c.ID, core.CreateRun{SourceRequestID: "second", Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "two"}}}}, "second", cfg("a")); core.AsError(e).HTTPStatus != 429 {
		t.Fatal("queue overflow accepted", e)
	}
}

func TestReadyFileCapacityAdmission(t *testing.T) {
	s, _ := setup(t)
	l := core.DefaultRuntimeLimits()
	l.MaxReadyFiles = 1
	s.SetRuntimeLimits(l)
	p := principal("a")
	f := core.InputFile{ID: "file1", ContentID: "blob", Filename: "one", Size: 1}
	if _, _, e := s.RegisterInputFile(ctx, p, f, "one"); e != nil {
		t.Fatal(e)
	}
	f.ID = "file2"
	if _, _, e := s.RegisterInputFile(ctx, p, f, "two"); core.AsError(e).HTTPStatus != 429 {
		t.Fatal("file limit not enforced", e)
	}
}
