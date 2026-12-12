package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPExportOnlyReturnsRecoverableSnapshots(t *testing.T) {
	for _, fixture := range []struct {
		name  string
		count int
		want  int
	}{
		{"fits restore limit", 40_000, http.StatusOK},
		{"exceeds restore limit", 60_000, http.StatusUnprocessableEntity},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			const nameLength = 64
			desk := strings.Repeat("a", nameLength)
			queue := &Queue{nextID: fixture.count + 1, items: make([]Ticket, fixture.count)}
			for i := range queue.items {
				queue.items[i] = Ticket{ID: i + 1, Status: "completed", Desk: desk}
			}
			server := httptest.NewServer(newHandler(queue))
			defer server.Close()
			response, err := server.Client().Get(server.URL + "/export")
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.StatusCode != fixture.want {
				t.Fatalf("GET /export = %d; want %d", response.StatusCode, fixture.want)
			}
			data, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			if fixture.want == http.StatusOK {
				reopened, err := RestoreQueue(data)
				if err != nil {
					t.Fatalf("download does not restore: %v", err)
				}
				if len(reopened.items) != fixture.count || reopened.nextID != fixture.count+1 {
					t.Fatalf("restored queue count=%d nextID=%d", len(reopened.items), reopened.nextID)
				}
			} else {
				var problem map[string]string
				if err := json.Unmarshal(data, &problem); err != nil || problem["erro"] != "snapshot excede 5 MiB" {
					t.Fatalf("expected a clear size error; got %s (%v)", data, err)
				}
			}
			if got := queue.Snapshot(); len(got) != fixture.count || queue.nextID != fixture.count+1 {
				t.Fatalf("export modified the queue: count=%d nextID=%d", len(got), queue.nextID)
			}
		})
	}
}
