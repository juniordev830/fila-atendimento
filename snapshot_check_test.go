package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckSnapshotCommandIsReadOnly(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fila.json")
	q := NewQueue()
	q.Issue()
	if err := q.SaveSnapshotFile(path); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := checkSnapshotCommand([]string{path}, &out, &stderr); code != 0 || stderr.Len() != 0 || out.String() != "Snapshot valido.\n" {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, &out, &stderr)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("o backup foi modificado")
	}
}

func TestCheckSnapshotCommandReportsInvalidInput(t *testing.T) {
	dir := t.TempDir()
	corrupt := filepath.Join(dir, "invalido.json")
	if err := os.WriteFile(corrupt, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		want int
	}{
		{nil, 2}, {[]string{corrupt, "extra"}, 2},
		{[]string{corrupt}, 1}, {[]string{filepath.Join(dir, "ausente.json")}, 1},
	} {
		var out, stderr bytes.Buffer
		if code := checkSnapshotCommand(tc.args, &out, &stderr); code != tc.want || out.Len() != 0 || stderr.Len() == 0 {
			t.Fatalf("args=%v code=%d stdout=%q stderr=%q", tc.args, code, &out, &stderr)
		}
	}
}
