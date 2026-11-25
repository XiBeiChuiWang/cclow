package artifact_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/XiBeiChuiWang/cclow/internal/artifact"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func TestImmutableArtifactBytesAndIdentity(t *testing.T) {
	store, e := artifact.NewLocal(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	scope := core.Artifact{TenantID: "a", ConversationID: "conv", RunID: "run", InvocationID: "inv", Kind: "published", Filename: "report.csv"}
	first, e := store.Put(context.Background(), scope, strings.NewReader("original"))
	if e != nil {
		t.Fatal(e)
	}
	same, e := store.Put(context.Background(), scope, strings.NewReader("original"))
	if e != nil || same.ID != first.ID {
		t.Fatal(same, e)
	}
	if _, e = store.Put(context.Background(), scope, strings.NewReader("changed")); core.AsError(e).Code != "ARTIFACT_CONFLICT" {
		t.Fatal("published bytes overwritten", e)
	}
	f, e := store.Open(context.Background(), first.ID)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	raw, _ := io.ReadAll(f)
	if string(raw) != "original" {
		t.Fatal(string(raw))
	}
	if _, e = store.Open(context.Background(), "../../etc/passwd"); e == nil {
		t.Fatal("unsafe artifact ID")
	}
}
