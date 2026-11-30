package mysql_test

import (
	"context"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"testing"
	"time"
)

func TestInputFileReferencesAreScopedAtomicAndDurable(t *testing.T) {
	s, dsn := setup(t)
	p := principal("a")
	file, _, e := s.RegisterInputFile(ctx, p, core.InputFile{ID: "file_one", Filename: "report.txt", Size: 5, SHA256: "checksum", ContentID: "artifact_bytes"}, "upload")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.GetInputFile(ctx, principal("b"), file.ID, false); core.AsError(e).HTTPStatus != 404 {
		t.Fatal(e)
	}
	other := p
	other.SubjectID = "different-app"
	if _, e = s.GetInputFile(ctx, other, file.ID, false); core.AsError(e).HTTPStatus != 404 {
		t.Fatal("cross-subject unbound file visible", e)
	}
	c := conversation(t, s, "a", "")
	_, _, e = s.SubmitRun(ctx, p, c.ID, core.CreateRun{SourceRequestID: "with-file", Input: core.Input{Content: []core.ContentBlock{{Type: "file_ref", FileID: file.ID}}}}, "run", cfg("a"))
	if e != nil {
		t.Fatal(e)
	}
	if e = s.DeleteInputFile(ctx, p, file.ID, "delete", false); core.AsError(e).HTTPStatus != 409 {
		t.Fatal("referenced input deleted", e)
	}
	reopened, e := storemysql.Open(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	claim, e := reopened.Claim(ctx, "worker", time.Second)
	if e != nil || claim == nil || len(claim.Config.InputFiles) != 1 || claim.Config.InputFiles[0].ContentID != "artifact_bytes" {
		t.Fatal(claim, e)
	}
}
func TestDeletedInputCannotBecomeRunReference(t *testing.T) {
	s, _ := setup(t)
	p := principal("a")
	file, _, e := s.RegisterInputFile(ctx, p, core.InputFile{ID: "file_delete", Filename: "unused", Size: 1, SHA256: "sum", ContentID: "bytes"}, "upload")
	if e != nil {
		t.Fatal(e)
	}
	if e = s.DeleteInputFile(ctx, p, file.ID, "delete", false); e != nil {
		t.Fatal(e)
	}
	c := conversation(t, s, "a", "")
	if _, _, e = s.SubmitRun(ctx, p, c.ID, core.CreateRun{SourceRequestID: "missing", Input: core.Input{Content: []core.ContentBlock{{Type: "file_ref", FileID: file.ID}}}}, "run", cfg("a")); e == nil {
		t.Fatal("deleted file attached")
	}
}

func TestUnadmittedCanceledInputFilesDoNotEnterLaterRun(t *testing.T) {
	s, _ := setup(t)
	p := principal("a")
	file, _, e := s.RegisterInputFile(ctx, p, core.InputFile{ID: "file_cancel", Filename: "canceled", Size: 1, SHA256: "sum", ContentID: "bytes"}, "upload")
	if e != nil {
		t.Fatal(e)
	}
	c := conversation(t, s, "a", "")
	first, _, e := s.SubmitRun(ctx, p, c.ID, core.CreateRun{SourceRequestID: "cancel-file", Input: core.Input{Content: []core.ContentBlock{{Type: "file_ref", FileID: file.ID}}}}, "first", cfg("a"))
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.RequestCancel(ctx, p, first.ID, "cancel"); e != nil {
		t.Fatal(e)
	}
	submit(t, s, c, "later", "later")
	claim, e := s.Claim(ctx, "worker", time.Second)
	if e != nil || claim == nil || len(claim.Config.InputFiles) != 0 {
		t.Fatal("canceled unadmitted file entered later context", claim, e)
	}
}

func TestInputFileDeleteSubmitRaceHasSingleOutcome(t *testing.T) {
	s, _ := setup(t)
	p := principal("a")
	c := conversation(t, s, "a", "")
	for i := 0; i < 8; i++ {
		id := fmt.Sprintf("file_race_%d", i)
		_, _, e := s.RegisterInputFile(ctx, p, core.InputFile{ID: id, Filename: "race", Size: 1, SHA256: "sum", ContentID: "bytes"}, "upload-"+id)
		if e != nil {
			t.Fatal(e)
		}
		start := make(chan struct{})
		submitted := make(chan error, 1)
		deleted := make(chan error, 1)
		go func() {
			<-start
			_, _, e := s.SubmitRun(ctx, p, c.ID, core.CreateRun{SourceRequestID: id, Input: core.Input{Content: []core.ContentBlock{{Type: "file_ref", FileID: id}}}}, "submit-"+id, cfg("a"))
			submitted <- e
		}()
		go func() { <-start; deleted <- s.DeleteInputFile(ctx, p, id, "delete-"+id, false) }()
		close(start)
		submitErr, deleteErr := <-submitted, <-deleted
		if submitErr == nil && deleteErr == nil || submitErr != nil && deleteErr != nil {
			t.Fatal("race did not serialize", submitErr, deleteErr)
		}
		if submitErr == nil {
			if _, e = s.GetInputFile(ctx, p, id, false); e != nil {
				t.Fatal("accepted Run lost referenced bytes metadata", e)
			}
		}
	}
}

func TestQueuedFilesReserveCumulativeConversationLimit(t *testing.T) {
	s, _ := setup(t)
	p := principal("a")
	c := conversation(t, s, "a", "")
	ids := []string{}
	for i := 0; i < 129; i++ {
		id := fmt.Sprintf("file_%03d", i)
		_, _, e := s.RegisterInputFile(ctx, p, core.InputFile{ID: id, Filename: "input", Size: 1, SHA256: "sum", ContentID: "bytes"}, "upload-"+id)
		if e != nil {
			t.Fatal(e)
		}
		ids = append(ids, id)
	}
	var first core.Run
	for batch := 0; batch < 4; batch++ {
		blocks := []core.ContentBlock{}
		for _, id := range ids[batch*32 : (batch+1)*32] {
			blocks = append(blocks, core.ContentBlock{Type: "file_ref", FileID: id})
		}
		r, _, e := s.SubmitRun(ctx, p, c.ID, core.CreateRun{SourceRequestID: fmt.Sprint(batch), Input: core.Input{Content: blocks}}, fmt.Sprint(batch), cfg("a"))
		if e != nil {
			t.Fatal(e)
		}
		if batch == 0 {
			first = r
		}
	}
	cmd := core.CreateRun{SourceRequestID: "overflow", Input: core.Input{Content: []core.ContentBlock{{Type: "file_ref", FileID: ids[128]}}}}
	if _, _, e := s.SubmitRun(ctx, p, c.ID, cmd, "overflow", cfg("a")); core.AsError(e).Code != "FILE_REFERENCE_LIMIT" {
		t.Fatal("queued reservation not included", e)
	}
	if _, _, e := s.RequestCancel(ctx, p, first.ID, "cancel-first"); e != nil {
		t.Fatal(e)
	}
	if _, _, e := s.SubmitRun(ctx, p, c.ID, cmd, "overflow", cfg("a")); e != nil {
		t.Fatal("canceled unadmitted files did not free conversation capacity", e)
	}
}

func TestUploadReservationSurvivesFailureAndReopen(t *testing.T) {
	s, dsn := setup(t)
	limits := core.DefaultRuntimeLimits()
	limits.MaxReadyFiles = 1
	s.SetRuntimeLimits(limits)
	p := principal("a")
	f := core.InputFile{ID: "pending", Filename: "file", Size: 1, SHA256: "sum"}
	saved, dup, e := s.ReserveInputFile(ctx, p, f, "upload")
	if e != nil || dup || saved.State != "uploading" {
		t.Fatal(saved, e)
	}
	if _, e = s.FinishInputUpload(ctx, p, f.ID, "upload", func(context.Context) (core.Artifact, error) {
		return core.Artifact{}, core.Conflict("CONTROLLED_STORAGE_FAILURE", "disk unavailable")
	}); e == nil {
		t.Fatal("expected injected storage failure")
	}
	other := f
	other.ID = "other"
	if _, _, e = s.ReserveInputFile(ctx, p, other, "other"); core.AsError(e).HTTPStatus != 429 {
		t.Fatal("pending reservation did not count", e)
	}
	reopened, e := storemysql.Open(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	reopened.SetRuntimeLimits(limits)
	saved, dup, e = reopened.ReserveInputFile(ctx, p, f, "upload")
	if e != nil || !dup || saved.State != "uploading" {
		t.Fatal(saved, e)
	}
	saved, e = reopened.FinishInputUpload(ctx, p, f.ID, "upload", func(context.Context) (core.Artifact, error) {
		return core.Artifact{ID: "bytes", Filename: "file", Size: 1, SHA256: "sum", MediaType: "text/plain"}, nil
	})
	if e != nil || saved.State != "ready" {
		t.Fatal(saved, e)
	}
	replay, dup, e := s.ReserveInputFile(ctx, p, f, "upload")
	if e != nil || !dup || replay.State != "ready" || replay.ID != saved.ID {
		t.Fatal(replay, e)
	}
}
