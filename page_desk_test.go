package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTicketSearchFiltersCurrentDeskBeforePage(t *testing.T) {
	q := NewQueue()
	for _, desk := range []string{"A", "B", "A"} {
		ticket := q.Issue()
		if _, err := q.Call(desk); err != nil {
			t.Fatal(err)
		}
		if _, err := q.Resolve(ticket.ID, "completed"); err != nil {
			t.Fatal(err)
		}
	}
	h := newHandler(q)
	request := func(query string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/tickets/search?"+query, nil))
		return w
	}
	w := request("desk=%20A%20&status=completed&offset=1&limit=1")
	if w.Code != http.StatusOK {
		t.Fatalf("search returned %d: %s", w.Code, w.Body)
	}
	var page struct {
		Items []Ticket
		Total int
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || len(page.Items) != 1 || page.Items[0].ID != 3 {
		t.Fatalf("filtered page: %+v", page)
	}
	for _, query := range []string{"desk=", "desk=A&desk=B"} {
		if got := request(query).Code; got != http.StatusBadRequest {
			t.Fatalf("%q returned %d", query, got)
		}
	}
}

func TestMalformedQueryNeverBroadensScope(t *testing.T) {
    q := NewQueue()
    q.Issue()
    q.Issue()
    h := newHandler(q)
    for _, path := range []string{
        "/tickets/search?desk=%ZZ", "/tickets/search?status=waiting;desk=A",
        "/tickets/search?status=waiting&limit=%ZZ",
        "/tickets/position?id=1&id=2", "/tickets/position?id=1&bogus=2",
        "/tickets/position?id=1&desk=%ZZ", "/tickets/position?id=01",
    } {
        w := httptest.NewRecorder()
        h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
        if w.Code != http.StatusBadRequest {
            t.Errorf("%s: expected 400, got %d", path, w.Code)
        }
    }
    for _, path := range []string{"/tickets/search?status=waiting&limit=1", "/tickets/position?id=1"} {
        w := httptest.NewRecorder()
        h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
        if w.Code != http.StatusOK { t.Fatalf("%s: %d", path, w.Code) }
    }
    if len(q.Snapshot()) != 2 { t.Fatal("read-only query changed queue") }
}
