package localexec

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestGenericUploadTypesAreDetectedFromBytes(t *testing.T) {
	ctx := context.Background()
	storage := New(t.TempDir(), "")
	tests := []struct {
		name string
		data []byte
		want string
	}{
		{"unnamed-asset", []byte("\x89PNG\r\n\x1a\nmore data"), "image/png"},
		{"document.bin", []byte("%PDF-1.4\ncontent"), "application/pdf"},
		{"opaque", []byte{0, 1, 2, 3}, "application/octet-stream"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := storage.PutFile(ctx, "tenant", "conversation", tc.name, "application/octet-stream", "input", bytes.NewReader(tc.data))
			if err != nil || got.MIME != tc.want {
				t.Fatalf("PutFile MIME = %q, %v; want %q", got.MIME, err, tc.want)
			}
		})
	}
}

func TestLegacyGenericAttachmentIsDetectedWithoutConsumingContent(t *testing.T) {
	ctx := context.Background()
	storage := New(t.TempDir(), "")
	data := []byte("%PDF-1.4\nlegacy document")
	file, err := storage.PutFile(ctx, "tenant", "conversation", "document.pdf", "application/pdf", "input", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	file.MIME = "application/octet-stream"
	dir, err := storage.fileDir("tenant", "conversation")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, file.ID, "meta.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	got, reader, err := storage.OpenFile(ctx, "tenant", "conversation", file.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	content, err := io.ReadAll(reader)
	if err != nil || got.MIME != "application/pdf" || !bytes.Equal(content, data) {
		t.Fatalf("legacy attachment MIME = %q, content = %q, err = %v", got.MIME, content, err)
	}
}
