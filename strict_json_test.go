package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotRejectsAmbiguousJSON(t *testing.T) {
	cases := []string{
		// A second tickets field silently discarded existing records at startup.
		`{"version":1,"next_id":2,"tickets":[{"id":1,"status":"waiting"}],"tickets":[]}`,
		`{"version":1,"next_id":2,"NEXT_ID":1,"tickets":[]}`,
		`{"version":1,"next_id":2,"tickets":[{"id":1,"status":"called","desk":"A","Desk":"B"}]}`,
		`{"version":1,"next_id":2,"tickets":[{"id":1,"status":"called","desk":"A","des\u212a":"B"}]}`,
		"{\"version\":1,\"next_id\":2,\"tickets\":[{\"id\":1,\"status\":\"called\",\"desk\":\"\xff\"}]}",
	}
	for i, input := range cases {
		if _, err := RestoreQueue([]byte(input)); err == nil {
			t.Errorf("ambiguous snapshot case %d accepted", i)
		}
	}
}

func TestHTTPRejectsAmbiguousJSONWithoutMutation(t *testing.T) {
	q := NewQueue()
	q.Issue()
	handler := newHandler(q)
	before, err := q.ExportSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ path, body string }{
		{"/call", `{"desk":"A","Desk":"B"}`},
		{"/call", "{\"desk\":\"\xff\"}"},
		{"/tickets/batch", `{"actions":[{"op":"issue"}],"actions":[{"op":"call","desk":"A"}]}`},
		{"/tickets/batch", `{"actions":[{"op":"call","desk":"A","desk":"B"}]}`},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, c.path, bytes.NewBufferString(c.body)))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s accepted ambiguous request: code %d", c.path, rec.Code)
		}
		after, err := q.ExportSnapshot()
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("%s changed queue: %s", c.path, after)
		}
	}
}

func TestDurableRejectsAmbiguousJSONAndPreservesSnapshot(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "queue.json")
	q, err := openStartupQueue(path, "0")
	if err != nil {
		t.Fatal(err)
	}
	handler := durableHandler(q, "", path)
	issue := httptest.NewRecorder()
	handler.ServeHTTP(issue, httptest.NewRequest(http.MethodPost, "/tickets", nil))
	if issue.Code != http.StatusCreated {
		t.Fatalf("initial issue code = %d", issue.Code)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ path, body string }{
		{"/call", `{"desk":"A","des\u212a":"B"}`},
		{"/tickets/batch", `{"actions":[{"op":"call","desk":"A","de\u0073k":"B"}]}`},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, c.path, bytes.NewBufferString(c.body)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("ambiguous durable request = %d", rec.Code)
		}
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("rejected requests changed persisted snapshot")
	}
	reopened, err := openStartupQueue(path, "1")
	if err != nil || len(reopened.Snapshot()) != 1 || reopened.Snapshot()[0].Status != "waiting" {
		t.Fatalf("reopened invalid queue: %v", err)
	}
}

func TestJSONRejectsAmbiguityWithoutRejectingLegacySnapshot(t *testing.T) {
	// Single case-insensitive fields and valid Unicode remain compatible with
	// Go's prior decoder behaviour. Empty queue snapshots generated with
	// tickets:null are likewise accepted.
	q, err := RestoreQueue([]byte(`{"VERSION":1,"NEXT_ID":2,"TICKETS":[{"ID":1,"STATUS":"called","DESK":"Guichê \ud83d\udcda"}]}`))
	if err != nil || q.Snapshot()[0].Desk != "Guichê 📚" {
		t.Fatalf("valid legacy snapshot: %v", err)
	}
	empty, err := NewQueue().ExportSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreQueue(empty); err != nil {
		t.Fatalf("empty snapshot: %v", err)
	}
}

func TestJSONRejectsInvalidSurrogateEscapes(t *testing.T) {
	for _, body := range []string{
		`{"desk":"\ud800"}`, `{"desk":"\udc00"}`, `{"desk":"\ud800x"}`,
		`{"desk":"\ud800\u0041"}`, `{"desk":"\ud800\ud800"}`,
		`{"desk":"\udc00\ud800"}`, `{"de\ud800sk":"A"}`,
	} {
		if err := rejectAmbiguousJSON([]byte(body)); err == nil {
			t.Errorf("accepted invalid Unicode escape: %s", body)
		}
	}
	for _, body := range []string{
		`{"desk":"\ud83d\udcda"}`, `{"desk":"\uD800\uDC00"}`,
		`{"desk":"\\ud800"}`, `{"desk":"�"}`, `{"desk":"\ufffd"}`,
		`{"desk":"\"x\u0041"}`,
	} {
		if err := rejectAmbiguousJSON([]byte(body)); err != nil {
			t.Errorf("rejected valid Unicode: %s: %v", body, err)
		}
	}
}

func TestInvalidSurrogateDoesNotMutateDurableQueue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	q, err := openStartupQueue(path, "0")
	if err != nil {
		t.Fatal(err)
	}
	handler := durableHandler(q, "", path)
	issue := httptest.NewRecorder()
	handler.ServeHTTP(issue, httptest.NewRequest(http.MethodPost, "/tickets", nil))
	if issue.Code != http.StatusCreated {
		t.Fatalf("initial issue=%d", issue.Code)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ path, body string }{
		{"/call", `{"desk":"\ud800"}`},
		{"/tickets/batch", `{"actions":[{"op":"issue"},{"op":"call","desk":"\udc00"}]}`},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, c.path, bytes.NewBufferString(c.body)))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s code=%d", c.path, rec.Code)
		}
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("durable snapshot mutated")
	}
	if _, err := RestoreQueue([]byte(`{"version":1,"next_id":2,"tickets":[{"id":1,"status":"called","desk":"\ud800"}]}`)); err == nil {
		t.Fatal("invalid persisted surrogate accepted")
	}
}
