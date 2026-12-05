package runtime

import (
	"context"
	"io"
	"strings"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type attachmentFiles map[string]domain.File

func (files attachmentFiles) OpenFile(_ context.Context, _, _, id string) (domain.File, io.ReadCloser, error) {
	file, found := files[id]
	if !found {
		return domain.File{}, nil, domain.ErrNotFound
	}
	return file, io.NopCloser(strings.NewReader("fixture")), nil
}

func TestWorkspaceAttachmentPromptContainsReadablePath(t *testing.T) {
	f := domain.File{ID: "txt", Name: "sample.txt", MIME: "text/plain"}
	w := &Worker{Files: attachmentFiles{f.ID: f}}
	run := domain.Run{ID: "run_test"}
	req := domain.ModelRequest{Messages: []domain.Message{
		{ID: "message", RunID: run.ID, Attachments: []domain.Attachment{{FileID: f.ID, Mode: "workspace"}}},
	}}
	if err := w.attach(context.Background(), run, &req); err != nil {
		t.Fatal(err)
	}
	if got := req.Messages[0].Text; !strings.Contains(got, "inputs/run_test/txt/sample.txt") {
		t.Fatalf("model cannot find the workspace attachment in %q", got)
	}
}

type workspaceCapture struct {
	domain.Executor
	staged []domain.File
}

func (w *workspaceCapture) PrepareWorkspaceInputs(_ context.Context, _ domain.Run, files []domain.File) error {
	w.staged = append(w.staged, files...)
	return nil
}

func TestModelOnlyAttachmentStaysOutOfWorkspace(t *testing.T) {
	picture := domain.File{ID: "image", Name: "sample.png", MIME: "image/png"}
	document := domain.File{ID: "pdf", Name: "sample.pdf", MIME: "application/pdf"}
	workspace := &workspaceCapture{}
	w := &Worker{Local: workspace, Files: attachmentFiles{picture.ID: picture, document.ID: document}}
	run := domain.Run{ID: "run_test"}
	req := domain.ModelRequest{
		Config: domain.ModelConfig{SupportsImage: true, SupportsPDF: true},
		Messages: []domain.Message{{ID: "message", RunID: run.ID,
			Attachments: []domain.Attachment{{FileID: picture.ID, Mode: "model"}, {FileID: document.ID, Mode: "both"}}}},
	}
	if err := w.attach(context.Background(), run, &req); err != nil {
		t.Fatal(err)
	}
	if len(req.Parts["message"]) != 2 || len(workspace.staged) != 1 || workspace.staged[0].ID != document.ID {
		t.Fatalf("parts=%+v workspace=%+v", req.Parts, workspace.staged)
	}
}
