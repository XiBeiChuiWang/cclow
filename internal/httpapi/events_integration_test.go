package httpapi_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func TestSSERejectsUnauthorizedAndInvalidCursorsBeforeOpeningStream(t *testing.T) {
	f := setup(t, provider(answer))
	c := f.conversation(t, "key-a", "binding", "")
	for _, tc := range []struct {
		name, key, query, header string
		status                   int
	}{
		{"missing key", "", "", "", 401},
		{"other tenant", "key-b", "", "", 404},
		{"denied scope", "denied", "", "", 404},
		{"malformed", "key-a", "", "not-an-event-id", 400},
		{"another conversation", "key-a", "", "other:0", 400},
		{"negative", "key-a", "", c.ID + ":-1", 400},
		{"ahead of history", "key-a", "", c.ID + ":999", 400},
		{"conflicting cursors", "key-a", c.ID + ":0", c.ID + ":1", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := f.url + "/v1/conversations/" + c.ID + "/events/stream"
			if tc.query != "" {
				path += "?after_event_id=" + tc.query
			}
			req, _ := http.NewRequest("GET", path, nil)
			if tc.key != "" {
				req.Header.Set("Authorization", "Bearer "+tc.key)
			}
			req.Header.Set("Last-Event-ID", tc.header)
			res, err := f.client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			raw, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatal(err)
			}
			expect(t, res, raw, tc.status)
			if !strings.HasPrefix(res.Header.Get("Content-Type"), "application/problem+json") {
				t.Fatal("error opened a stream instead of returning a problem", res.Header)
			}
			var problem struct{ Code string }
			if err := json.Unmarshal(raw, &problem); err != nil || problem.Code == "" {
				t.Fatalf("invalid problem: %s", raw)
			}
		})
	}
}

func TestSSEReplaysMultiplePagesWithoutGapsOrDuplicates(t *testing.T) {
	f := setup(t, provider(answer))
	c := f.conversation(t, "key-a", "binding", "")
	var last core.Run
	for i := 0; i < 22; i++ {
		last = f.submit(t, c, "key-a", fmt.Sprintf("history-%d", i))
	}
	if r := f.terminal(t, last.ID); r.Status != "succeeded" {
		t.Fatal("history did not complete", r)
	}
	current, err := f.store.GetConversation(context.Background(), "a", c.ID)
	if err != nil {
		t.Fatal(err)
	}
	head, _ := strconv.ParseInt(current.Seq, 10, 64)
	if head-5 <= 100 {
		t.Fatal("fixture must cross the stream replay page boundary", head)
	}
	for _, cursorMode := range []string{"header", "query"} {
		t.Run(cursorMode, func(t *testing.T) {
			path := f.url + "/v1/conversations/" + c.ID + "/events/stream"
			cursor := c.ID + ":5"
			if cursorMode == "query" {
				path += "?after_event_id=" + cursor
			}
			req, _ := http.NewRequest("GET", path, nil)
			req.Header.Set("Authorization", "Bearer key-a")
			if cursorMode == "header" {
				req.Header.Set("Last-Event-ID", cursor)
			}
			res, err := f.client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") || res.Header.Get("X-Accel-Buffering") != "no" {
				t.Fatal("invalid SSE headers", res.Status, res.Header)
			}
			scanner := bufio.NewScanner(res.Body)
			var eventID, kind, data string
			next := int64(6)
			for scanner.Scan() {
				line := scanner.Text()
				switch {
				case strings.HasPrefix(line, "id:"):
					eventID = strings.TrimSpace(strings.TrimPrefix(line, "id:"))
				case strings.HasPrefix(line, "event:"):
					kind = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
				case strings.HasPrefix(line, "data:"):
					data = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
				case line == "":
					if eventID != "" {
						if eventID != fmt.Sprintf("%s:%d", c.ID, next) {
							t.Fatalf("gap or duplicate: wanted seq %d, got %q", next, eventID)
						}
						var event core.Event
						if err := json.Unmarshal([]byte(data), &event); err != nil || event.ID != eventID || event.Type != kind || event.TenantID != "a" {
							t.Fatalf("invalid durable event: %s", data)
						}
						next++
						if next > head {
							return
						}
					} else if kind == "stream.error" {
						t.Fatalf("replay failed: %s", data)
					}
					eventID, kind, data = "", "", ""
				}
			}
			t.Fatalf("stream ended before seq %d: %v", head, scanner.Err())
		})
	}
}
