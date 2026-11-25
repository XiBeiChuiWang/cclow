package httpapi_test

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func TestManualCompactionQueuesAndPreservesMessages(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var focusSeen atomic.Bool
	f := setup(t, provider(func(ctx context.Context, q core.ModelRequest, _ func(core.Delta)) (core.ModelResponse, error) {
		if q.Purpose == "compaction" {
			focusSeen.Store(strings.Contains(q.Messages[len(q.Messages)-1].Content, "keep references"))
			return core.ModelResponse{Text: "Goal: answer. Decisions: preserve references. Pending: none.", FinishReason: "stop"}, nil
		}
		close(entered)
		select {
		case <-release:
			return core.ModelResponse{Text: "normal answer", FinishReason: "stop"}, nil
		case <-ctx.Done():
			return core.ModelResponse{}, ctx.Err()
		}
	}))
	c := f.conversation(t, "key-a", "binding", "")
	r := f.submit(t, c, "key-a", "normal")
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("model not entered")
	}
	path := "/v1/conversations/" + c.ID + "/compactions"
	res, b := f.request(t, "POST", path, "key-a", "compact", `{"focus":"keep references"}`)
	expect(t, res, b, 202)
	op := decode[core.Operation](t, b)
	if op.ID == "" || res.Header.Get("Location") != "/v1/operations/"+op.ID {
		t.Fatal("operation location", string(b), res.Header)
	}
	res, b = f.request(t, "POST", path, "key-a", "compact", `{"focus":"keep references"}`)
	expect(t, res, b, 202)
	if decode[core.Operation](t, b).ID != op.ID {
		t.Fatal("duplicate maintenance operation")
	}
	res, b = f.request(t, "POST", path, "key-a", "compact", `{"focus":"different"}`)
	expect(t, res, b, 409)
	res, b = f.request(t, "GET", "/v1/operations/"+op.ID, "key-a", "", nil)
	expect(t, res, b, 200)
	if decode[core.Operation](t, b).Status != "queued" {
		t.Fatal("compaction did not wait for conversation", string(b))
	}
	res, b = f.request(t, "GET", "/v1/operations/"+op.ID, "key-b", "", nil)
	expect(t, res, b, 404)
	res, b = f.request(t, "POST", path, "key-a", "cancel-later", `{}`)
	expect(t, res, b, 202)
	cancelOp := decode[core.Operation](t, b)
	res, b = f.request(t, "POST", "/v1/operations/"+cancelOp.ID+"/cancellations", "key-a", "cancel-op", `{}`)
	expect(t, res, b, 202)
	if decode[core.Operation](t, b).Status != "canceled" {
		t.Fatal("queued maintenance was not canceled", string(b))
	}
	close(release)
	f.terminal(t, r.ID)
	for until := time.Now().Add(3 * time.Second); ; {
		res, b = f.request(t, "GET", "/v1/operations/"+op.ID, "key-a", "", nil)
		expect(t, res, b, 200)
		op = decode[core.Operation](t, b)
		if op.Status == "succeeded" {
			break
		}
		if op.Status == "failed" || time.Now().After(until) {
			t.Fatal("maintenance failed", string(b))
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !focusSeen.Load() {
		t.Fatal("manual focus not passed as summary data")
	}
	messages, e := f.store.Messages(context.Background(), "a", c.ID, 0, 100)
	if e != nil || len(messages) != 2 {
		t.Fatal("maintenance added fake chat messages", messages, e)
	}
	res, b = f.request(t, "GET", path, "key-a", "", nil)
	expect(t, res, b, 200)
	compactions := decode[core.Page[core.Compaction]](t, b)
	if len(compactions.Items) != 1 || compactions.Items[0].RunID != op.RunID {
		t.Fatal("summary missing", string(b))
	}
	id := compactions.Items[0].ID
	res, b = f.request(t, "GET", path+"/"+id, "key-b", "", nil)
	expect(t, res, b, 404)
	res, b = f.request(t, "GET", "/v1/operations", "denied", "", nil)
	expect(t, res, b, 200)
	if len(decode[core.Page[core.Operation]](t, b).Items) != 0 {
		t.Fatal("maintenance list leaked")
	}
}

func TestCancelRunningManualSummaryLeavesNoCheckpoint(t *testing.T) {
	entered := make(chan struct{})
	f := setup(t, provider(func(ctx context.Context, q core.ModelRequest, _ func(core.Delta)) (core.ModelResponse, error) {
		if q.Purpose == "compaction" {
			close(entered)
			<-ctx.Done()
			return core.ModelResponse{}, ctx.Err()
		}
		return core.ModelResponse{Text: "answer", FinishReason: "stop"}, nil
	}))
	c := f.conversation(t, "key-a", "binding", "")
	r := f.submit(t, c, "key-a", "normal")
	f.terminal(t, r.ID)
	path := "/v1/conversations/" + c.ID + "/compactions"
	res, b := f.request(t, "POST", path, "key-a", "compact", `{}`)
	expect(t, res, b, 202)
	op := decode[core.Operation](t, b)
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("summary not started")
	}
	res, b = f.request(t, "POST", "/v1/operations/"+op.ID+"/cancellations", "key-a", "cancel", `{}`)
	expect(t, res, b, 202)
	for until := time.Now().Add(3 * time.Second); ; {
		res, b = f.request(t, "GET", "/v1/operations/"+op.ID, "key-a", "", nil)
		expect(t, res, b, 200)
		if decode[core.Operation](t, b).Status == "canceled" {
			break
		}
		if time.Now().After(until) {
			t.Fatal("summary cancellation timed out", string(b))
		}
		time.Sleep(10 * time.Millisecond)
	}
	res, b = f.request(t, "GET", path, "key-a", "", nil)
	expect(t, res, b, 200)
	if len(decode[core.Page[core.Compaction]](t, b).Items) != 0 {
		t.Fatal("canceled summary was committed", string(b))
	}
}
