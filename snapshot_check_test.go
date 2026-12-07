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

func TestCheckSnapshotCommandComparesNextIDWithoutWriting(t *testing.T) {
	dir := t.TempDir()
	snapshot := func(name string, issued int) string {
		t.Helper()
		path := filepath.Join(dir, name)
		q := NewQueue()
		for i := 0; i < issued; i++ {
			q.Issue()
		}
		if err := q.SaveSnapshotFile(path); err != nil {
			t.Fatal(err)
		}
		return path
	}
	older := snapshot("mais-antigo.json", 1)
	current := snapshot("atual.json", 2)
	newer := snapshot("mais-recente.json", 3)
	before, err := os.ReadFile(current)
	if err != nil {
		t.Fatal(err)
	}
	backupBefore, err := os.ReadFile(older)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		want int
		text string
	}{
		{[]string{older, "--against-current", current}, 1, "O backup reduziria a sequencia de senhas.\n"},
		{[]string{current, "--against-current", current}, 0, "Snapshots validos; a sequencia nao retrocede.\n"},
		{[]string{newer, "--against-current", current}, 0, "Snapshots validos; a sequencia nao retrocede.\n"},
		{[]string{newer, "--against-current", filepath.Join(dir, "ausente.json")}, 1, "Nao foi possivel validar o snapshot.\n"},
		{[]string{newer, "--against-current"}, 2, ""},
		{[]string{newer, "--against-current", " "}, 2, ""},
		{[]string{newer, "--unknown", current}, 2, ""},
	} {
		var out, stderr bytes.Buffer
		code := checkSnapshotCommand(tc.args, &out, &stderr)
		if code != tc.want {
			t.Fatalf("args=%v code=%d stdout=%q stderr=%q", tc.args, code, &out, &stderr)
		}
		if tc.want == 0 && (out.String() != tc.text || stderr.Len() != 0) {
			t.Fatalf("stdout=%q stderr=%q", &out, &stderr)
		}
		if tc.want != 0 && (out.Len() != 0 || stderr.Len() == 0 || (tc.text != "" && stderr.String() != tc.text)) {
			t.Fatalf("stdout=%q stderr=%q", &out, &stderr)
		}
	}
	after, err := os.ReadFile(current)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("o snapshot atual foi modificado")
	}
	backupAfter, err := os.ReadFile(older)
	if err != nil || !bytes.Equal(backupBefore, backupAfter) {
		t.Fatal("o backup foi modificado")
	}
}
