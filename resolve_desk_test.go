package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResolveChecksCurrentDesk(t *testing.T) {
	server := httptest.NewServer(newHandler(NewQueue()))
	defer server.Close()
	post := func(path, body string, status int) Ticket {
		t.Helper()
		response, err := server.Client().Post(server.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != status {
			t.Fatalf("%s: got %d, want %d", path, response.StatusCode, status)
		}
		var ticket Ticket
		if status == http.StatusOK || status == http.StatusCreated {
			if err := json.NewDecoder(response.Body).Decode(&ticket); err != nil {
				t.Fatal(err)
			}
		}
		return ticket
	}

	for id := 1; id <= 2; id++ {
		ticket := post("/tickets", "", http.StatusCreated)
		if ticket.ID != id {
			t.Fatalf("got ticket %v, want ID %d", ticket, id)
		}
	}
	if ticket := post("/call", `{"desk":"A"}`, http.StatusOK); ticket.ID != 1 {
		t.Fatalf("call must select first ticket: %v", ticket)
	}
	post("/call", `{"desk":"A"}`, http.StatusConflict)
	post("/transfer", `{"id":1,"source":"A","destination":"B"}`, http.StatusOK)
	post("/resolve", `{"id":1,"status":"completed","expected_desk":"A"}`, http.StatusConflict)
	post("/resolve", `{"id":1,"status":"completed","expected_desk":"  "}`, http.StatusBadRequest)

	// The first operation of this failed batch must not reserve an ID.
	post("/tickets/batch", `{"actions":[{"op":"issue"},{"op":"resolve","id":1,"status":"completed","expected_desk":"A"}]}`, http.StatusConflict)
	if ticket := post("/tickets", "", http.StatusCreated); ticket.ID != 3 {
		t.Fatalf("failed batch consumed an ID: %v", ticket)
	}
	if ticket := post("/resolve", `{"id":1,"status":"completed","expected_desk":" B "}`, http.StatusOK); ticket.Desk != "B" || ticket.Status != "completed" {
		t.Fatalf("wrong resolved ticket: %v", ticket)
	}
	if ticket := post("/call", `{"desk":"B"}`, http.StatusOK); ticket.ID != 2 {
		t.Fatalf("resolved desk not reusable, or FIFO changed: %v", ticket)
	}
	post("/tickets/batch", `{"actions":[{"op":"resolve","id":2,"status":"absent","expected_desk":" B "}]}`, http.StatusOK)
	post("/call", `{"desk":"B"}`, http.StatusOK)
	post("/resolve", `{"id":3,"status":"absent"}`, http.StatusOK)
}
