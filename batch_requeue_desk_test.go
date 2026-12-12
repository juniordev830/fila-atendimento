package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDurableBatchRequeueChecksExpectedDesk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	queue, err := openDurableQueue(path)
	if err != nil {
		t.Fatal(err)
	}
	post := func(handler http.Handler, path, body string, want int) []byte {
		t.Helper()
		reply := persistentRequest(handler, http.MethodPost, path, body, "")
		if reply.Code != want {
			t.Fatalf("%s %s: status = %d, want %d; body = %s", path, body, reply.Code, want, reply.Body)
		}
		return reply.Body.Bytes()
	}
	handler := durableHandler(queue, "", path)
	post(handler, "/tickets", "", http.StatusCreated)
	post(handler, "/call", `{"desk":"A"}`, http.StatusOK)
	post(handler, "/transfer", `{"id":1,"source":"A","destination":"B"}`, http.StatusOK)

	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	stale := post(handler, "/tickets/batch",
		`{"actions":[{"op":"issue"},{"op":"requeue","id":1,"expected_desk":"A"}]}`, http.StatusConflict)
	var failure map[string]string
	if err := json.Unmarshal(stale, &failure); err != nil {
		t.Fatal(err)
	}
	if want := "operacao 2: " + ErrDeskMismatch.Error(); failure["erro"] != want {
		t.Fatalf("conflict = %q, want %q", failure["erro"], want)
	}
	post(handler, "/tickets/batch",
		`{"actions":[{"op":"requeue","id":1,"expected_desk":" "}]}`, http.StatusBadRequest)
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("rejected batch changed the durable snapshot")
	}
	called := Ticket{ID: 1, Status: "called", Desk: "B"}
	if got := queue.Snapshot(); !slices.Equal(got, []Ticket{called}) {
		t.Fatalf("rejected batch changed live tickets: %+v", got)
	}
	restarted, err := openDurableQueue(path)
	if err != nil {
		t.Fatal(err)
	}
	handler = durableHandler(restarted, "", path)
	post(handler, "/call", `{"desk":"B"}`, http.StatusConflict)

	post(handler, "/tickets/batch",
		`{"dry_run":true,"actions":[{"op":"requeue","id":1,"expected_desk":"A"}]}`, http.StatusConflict)
	post(handler, "/tickets/batch",
		`{"dry_run":true,"actions":[{"op":"requeue","id":1,"expected_desk":" B "}]}`, http.StatusOK)
	if got := restarted.Snapshot(); !slices.Equal(got, []Ticket{called}) {
		t.Fatalf("dry run changed live tickets: %+v", got)
	}
	post(handler, "/tickets/batch",
		`{"actions":[{"op":"requeue","id":1,"expected_desk":" B "},{"op":"issue"},{"op":"call","desk":"B"}]}`, http.StatusOK)
	post(handler, "/tickets/batch", `{"actions":[{"op":"requeue","id":1}]}`, http.StatusOK)
	reloaded, err := openDurableQueue(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []Ticket{{ID: 1, Status: "waiting"}, {ID: 2, Status: "waiting"}}
	if got := reloaded.Snapshot(); !slices.Equal(got, want) {
		t.Fatalf("after successful batches and restart: tickets = %+v, want %+v", got, want)
	}
}
