package main

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestIssueStopsBeforeSequenceWrapInMemory(t *testing.T) {
	maximum := int(^uint(0) >> 1)
	queue, err := RestoreQueue([]byte(fmt.Sprintf(
		`{"version":1,"next_id":%d,"tickets":[]}`, maximum-1,
	)))
	if err != nil {
		t.Fatal(err)
	}
	handler := newHandler(queue)
	issued := persistentRequest(handler, http.MethodPost, "/tickets", "", "")
	if issued.Code != http.StatusCreated {
		t.Fatalf("last available ticket: %d %s", issued.Code, issued.Body.String())
	}
	before, err := queue.ExportSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if got := queue.Snapshot(); len(got) != 1 || got[0].ID != maximum-1 {
		t.Fatalf("queue = %+v", got)
	}
	for i := 0; i < 2; i++ {
		rejected := persistentRequest(handler, http.MethodPost, "/tickets", "", "")
		if rejected.Code != http.StatusServiceUnavailable ||
			!strings.Contains(rejected.Body.String(), ErrBatchIDOverflow.Error()) {
			t.Fatalf("exhausted sequence: %d %s", rejected.Code, rejected.Body.String())
		}
	}
	if got := queue.Issue(); (got != Ticket{}) {
		t.Fatalf("direct issuance returned a ticket after exhaustion: %+v", got)
	}
	after, err := queue.ExportSnapshot()
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("rejected issuance modified the snapshot: %s (%v)", after, err)
	}
}
