package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotFileRejectsFinalLinksWithoutReplacing(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.json")
	q := NewQueue()
	q.Issue()
	if err := q.SaveSnapshotFile(target); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"existing", "dangling"} {
		t.Run(name, func(t *testing.T) {
			link := filepath.Join(dir, name+".json")
			destination := target
			if name == "dangling" {
				destination = filepath.Join(dir, "missing.json")
			}
			if err := os.Symlink(destination, link); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			if _, err := LoadSnapshotFile(link); err == nil || errors.Is(err, os.ErrNotExist) {
				t.Errorf("expected rejection of link, got %v", err)
			}
			if _, err := openStartupQueue(link, "0"); err == nil {
				t.Error("startup accepted linked snapshot")
			}
			if err := q.SaveSnapshotFile(link); err == nil {
				t.Error("save accepted linked snapshot")
			}
			if got, err := os.Readlink(link); err != nil || got != destination {
				t.Errorf("link changed: %q %v", got, err)
			}
			if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, before) {
				t.Errorf("target changed: %v", err)
			}
		})
	}
}
