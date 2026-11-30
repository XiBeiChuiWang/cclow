package httpapi_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/artifact"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"
)

func uploadFile(t *testing.T, f *fixture, key, id, filename, text, binding string) (*http.Response, []byte) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, e := writer.CreateFormFile("file", filename)
	if e != nil {
		t.Fatal(e)
	}
	io.WriteString(part, text)
	if binding != "" {
		writer.WriteField("binding_id", binding)
	}
	writer.Close()
	req, _ := http.NewRequest("POST", f.url+"/v1/files", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Idempotency-Key", id)
	res, e := f.client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, b
}
func TestInputUploadReferenceAndDeleteContract(t *testing.T) {
	f := setup(t, provider(answer))
	res, b := uploadFile(t, f, "key-a", "upload-one", "../../report.txt", "file contents", "")
	expect(t, res, b, 201)
	file := decode[core.InputFile](t, b)
	sum := sha256.Sum256([]byte("file contents"))
	if file.Filename != "report.txt" || file.SHA256 != hex.EncodeToString(sum[:]) || strings.Contains(string(b), "content_id") {
		t.Fatal(string(b))
	}
	res, b = f.request(t, "GET", "/v1/files/"+file.ID+"/content", "key-a", "", nil)
	expect(t, res, b, 200)
	if string(b) != "file contents" {
		t.Fatal(string(b))
	}
	res, b = f.request(t, "GET", "/v1/files/"+file.ID, "key-b", "", nil)
	expect(t, res, b, 404)
	res, b = f.request(t, "POST", "/v1/conversations", "key-a", "conversation", `{"binding_id":"binding"}`)
	expect(t, res, b, 201)
	conv := decode[core.Conversation](t, b)
	raw, _ := json.Marshal(core.CreateRun{SourceRequestID: "input-file", Input: core.Input{Content: []core.ContentBlock{{Type: "file_ref", FileID: file.ID}, {Type: "text", Text: "Read the uploaded file"}}}})
	res, b = f.request(t, "POST", "/v1/conversations/"+conv.ID+"/runs", "key-a", "file-run", json.RawMessage(raw))
	expect(t, res, b, 202)
	res, b = f.request(t, "DELETE", "/v1/files/"+file.ID, "key-a", "delete", nil)
	expect(t, res, b, 409)
}

func TestRealDockerUploadToAgentInputFile(t *testing.T) {
	socket := os.Getenv("CCLOW_TEST_DOCKER_SOCKET")
	if socket == "" {
		t.Skip("requires Docker")
	}
	root, e := filepath.Abs("../../.superpowers/docker-integration")
	if e != nil {
		t.Fatal(e)
	}
	os.MkdirAll(root, 0700)
	root, e = os.MkdirTemp(root, "http-input-")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(root)
	var fileID atomic.Value
	var read atomic.Bool
	model := provider(func(_ context.Context, q core.ModelRequest, _ func(core.Delta)) (core.ModelResponse, error) {
		if q.Messages[len(q.Messages)-1].Role == "tool" {
			if !strings.Contains(q.Messages[len(q.Messages)-1].Content, "end-to-end-file") {
				return core.ModelResponse{}, core.Invalid("MISSING_FILE", "uploaded bytes not visible")
			}
			read.Store(true)
			return core.ModelResponse{Text: "read input", FinishReason: "stop"}, nil
		}
		args, _ := json.Marshal(map[string]string{"path": "inputs/" + fileID.Load().(string)})
		return core.ModelResponse{FinishReason: "tool_calls", ToolCalls: []core.ToolCall{{ID: "read-input", Name: "read_file", Arguments: string(args)}}}, nil
	})
	f := setupConfigured(t, model, func(cfg *config.Config) {
		cfg.Environment.DataRoot = root
		cfg.Tenants[0].Execution = &core.ExecutionConfig{Image: os.Getenv("CCLOW_TEST_EXECUTOR_IMAGE"), UID: os.Getuid(), GID: os.Getgid(), MemoryMiB: 128, CPUMillis: 500, PIDs: 32, Network: "none", TimeoutSeconds: 10}
	}, func(files *artifact.Local) core.ToolExecutor {
		d, e := environment.NewDocker(environment.Options{DataRoot: root, Socket: socket, Artifacts: files})
		if e != nil {
			t.Fatal(e)
		}
		return &inputDocker{Docker: d, t: t}
	})
	res, b := uploadFile(t, f, "key-a", "e2e-upload", "input.txt", "end-to-end-file", "")
	expect(t, res, b, 201)
	file := decode[core.InputFile](t, b)
	fileID.Store(file.ID)
	conv := f.conversation(t, "key-a", "binding", "")
	res, b = f.request(t, "POST", "/v1/conversations/"+conv.ID+"/runs", "key-a", "file-e2e", core.CreateRun{SourceRequestID: "e2e", Input: core.Input{Content: []core.ContentBlock{{Type: "file_ref", FileID: file.ID}}}})
	expect(t, res, b, 202)
	run := decode[core.Run](t, b)
	if done := f.terminal(t, run.ID); done.Status != "succeeded" || !read.Load() {
		t.Fatal(done)
	}
}

type inputDocker struct {
	*environment.Docker
	t *testing.T
}

func (d *inputDocker) Prepare(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) error {
	e := d.Docker.Prepare(ctx, v, cfg)
	d.t.Cleanup(func() { d.Docker.RemoveTask(context.Background(), v, cfg) })
	return e
}

func TestInputUploadSizeAndUnboundSubjectScope(t *testing.T) {
	f := setup(t, provider(answer))
	res, b := uploadFile(t, f, "key-a", "private", "private.txt", "private", "")
	expect(t, res, b, 201)
	file := decode[core.InputFile](t, b)
	res, b = f.request(t, "GET", "/v1/files/"+file.ID, "isolated", "", nil)
	expect(t, res, b, 404)
	res, b = uploadFile(t, f, "key-a", "oversized", "large.bin", strings.Repeat("x", (20<<20)+1), "")
	expect(t, res, b, 413)
	res, b = uploadFile(t, f, "key-a", "shared", "shared.txt", "shared", "binding")
	expect(t, res, b, 201)
	shared := decode[core.InputFile](t, b)
	res, b = f.request(t, "GET", "/v1/files/"+shared.ID, "isolated", "", nil)
	expect(t, res, b, 404)
	res, b = f.request(t, "GET", "/v1/files/"+shared.ID, "denied", "", nil)
	expect(t, res, b, 404)
}

func TestRejectedUploadDoesNotPublishOrPoisonRetry(t *testing.T) {
	f := setupConfigured(t, provider(answer), func(c *config.Config) { c.Limits.MaxReadyFiles = 1 })
	res, b := uploadFile(t, f, "key-a", "first", "one.txt", "one", "")
	expect(t, res, b, 201)
	first := decode[core.InputFile](t, b)
	for _, key := range []string{"retry", "another", "third"} {
		res, b = uploadFile(t, f, "key-a", key, "blocked.txt", "blocked-"+key, "")
		expect(t, res, b, 429)
	}
	files, e := os.ReadDir(filepath.Join(f.artifactRoot, "artifacts"))
	if e != nil {
		t.Fatal(e)
	}
	if len(files) != 1 {
		t.Fatal("rejected upload left permanent bytes", len(files))
	}
	res, b = f.request(t, "DELETE", "/v1/files/"+first.ID, "key-a", "delete-first", nil)
	expect(t, res, b, 204)
	res, b = uploadFile(t, f, "key-a", "retry", "different.txt", "changed after rejection", "")
	expect(t, res, b, 201)
}

func TestUploadLongUTF8Filename(t *testing.T) {
	f := setup(t, provider(answer))
	res, b := uploadFile(t, f, "key-a", "long-name", strings.Repeat("文", 100)+".txt", "bytes", "")
	expect(t, res, b, 201)
	file := decode[core.InputFile](t, b)
	if !utf8.ValidString(file.Filename) || len(file.Filename) > 200 {
		t.Fatal(file.Filename)
	}
}
