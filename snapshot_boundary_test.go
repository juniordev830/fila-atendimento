package main

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestDurableQueuePreservesRecoverableSnapshotWhenSequenceExhausts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fila.json")
	maximum := int(^uint(0) >> 1)
	// Synthetic imported checkpoint exercises the boundary without issuing a large queue.
	initial := []byte(fmt.Sprintf(
		"{\"version\":1,\"next_id\":%d,\"tickets\":[]}", maximum-1,
	))
	if err := os.WriteFile(path, initial, 0600); err != nil {
		t.Fatal(err)
	}

	queue, err := openDurableQueue(path)
	if err != nil {
		t.Fatal(err)
	}
	handler := durableHandler(queue, "", path)
	for i, want := range []int{http.StatusCreated, http.StatusServiceUnavailable} {
		response := persistentRequest(handler, http.MethodPost, "/tickets", "", "")
		if response.Code != want {
			t.Fatalf("issue %d status = %d, want %d; body: %s", i+1, response.Code, want, response.Body.String())
		}
	}
	if got := queue.Snapshot(); len(got) != 1 || got[0].ID != maximum-1 || queue.nextID != maximum {
		t.Fatalf("failed write changed the live queue: tickets=%+v next=%d", got, queue.nextID)
	}

	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := queue.ExportSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(saved, expected) {
		t.Fatalf("checkpoint differs from the last recoverable state: %s", saved)
	}

	reopened, err := openDurableQueue(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.Snapshot(); len(got) != 1 || got[0].ID != maximum-1 || reopened.nextID != maximum {
		t.Fatalf("last ticket or next ID not recovered: tickets=%+v next=%d", got, reopened.nextID)
	}
}
