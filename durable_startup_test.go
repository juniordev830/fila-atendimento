package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenStartupQueueRequiresExistingSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	if _, err := openStartupQueue(path, "1"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing snapshot: got %v, want not-exist error", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the strict startup must not create a snapshot: %v", err)
	}

	initial, err := openStartupQueue(path, "")
	if err != nil {
		t.Fatal(err)
	}
	initial.Issue()
	if err := initial.SaveSnapshotFile(path); err != nil {
		t.Fatal(err)
	}
	recovered, err := openStartupQueue(path, "1")
	if err != nil {
		t.Fatal(err)
	}
	if got := recovered.Issue().ID; got != 2 {
		t.Fatalf("recovered next ID = %d, want 2", got)
	}
}

func TestOpenStartupQueueRejectsInvalidSettingsAndCorruption(t *testing.T) {
	if _, err := openStartupQueue("", "1"); err == nil {
		t.Fatal("strict mode requires QUEUE_FILE")
	}
	path := filepath.Join(t.TempDir(), "queue.json")
	if _, err := openStartupQueue(path, "yes"); err == nil {
		t.Fatal("invalid mode must fail before initializing")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid configuration created a snapshot: %v", err)
	}
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := openStartupQueue(path, "1"); err == nil {
		t.Fatal("strict mode should reject a corrupt snapshot")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "broken" {
		t.Fatalf("corrupt snapshot was replaced: %q, %v", data, err)
	}
}
