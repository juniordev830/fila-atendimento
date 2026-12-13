package main

import (
	"encoding/csv"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestReportCSVStatusFilter(t *testing.T) {
	q := makeReportQueue(t)
	h := newHandler(q)
	before := q.Snapshot()
	for _, tc := range []struct {
		name, query string
		want        [][]string
	}{
		{"waiting with range", "status=waiting&from_id=4&to_id=5", [][]string{{"5", "waiting", ""}}},
		{"called preserves desk", "status=called", [][]string{{"4", "called", "A"}}},
		{"cancelled", "status=cancelled", [][]string{{"3", "cancelled", ""}}},
		{"completed", "status=completed", [][]string{{"1", "completed", "A"}}},
		{"absent", "status=absent", [][]string{{"2", "absent", "B"}}},
		{"no matches", "status=completed&from_id=2", nil},
		{"desk", "desk=A", [][]string{{"1", "completed", "A"}, {"4", "called", "A"}}},
		{"desk trims spaces and combines filters", "desk=%20A%20&status=called&from_id=2&to_id=4", [][]string{{"4", "called", "A"}}},
		{"desk comparison is exact", "desk=a", nil},
		{"desk with no matches in range", "desk=A&to_id=2&status=called", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/reports/export.csv?"+tc.query, nil))
			if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("unexpected response %d: %s", rec.Code, rec.Body.String())
			}
			got, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
			want := append([][]string{{"id", "status", "desk"}}, tc.want...)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("CSV: got %v (%v), want %v", got, err, want)
			}
		})
	}

	for _, path := range []string{
		"/reports/export.csv?status=",
		"/reports/export.csv?status=unknown",
		"/reports/export.csv?status=waiting&status=called",
		"/reports/export.csv?status=waiting&from_id=6&to_id=2",
		"/reports/export.csv?desk=",
		"/reports/export.csv?desk=%20",
		"/reports/export.csv?desk=A&desk=B",
		"/reports/export.csv?desk=A%00B",
		"/reports/summary?desk=A",
		"/reports/desks?desk=A",
		"/reports/summary?status=waiting",
		"/reports/desks?status=waiting",
	} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusBadRequest || rec.Header().Get("Content-Disposition") != "" {
				t.Fatalf("unexpected response %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
	legacy, err := q.ExportReportCSV(1, int(^uint(0)>>1))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/reports/export.csv", nil))
	if err != nil || rec.Code != http.StatusOK || rec.Body.String() != legacy {
		t.Fatalf("export without status changed: %d, %v", rec.Code, err)
	}
	if !reflect.DeepEqual(q.Snapshot(), before) {
		t.Fatal("read-only reports mutated the queue")
	}
}

func TestReportCSVStatusKeepsRangeLimit(t *testing.T) {
	q := NewQueue()
	for i := 0; i < 10001; i++ {
		q.Issue()
	}
	h := newHandler(q)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/reports/export.csv?status=completed&desk=A", nil))
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Disposition") != "" {
		t.Fatalf("over limit: %d, %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/reports/export.csv?status=completed&desk=A&to_id=10000", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "id,status,desk\n" {
		t.Fatalf("at limit: %d, %s", rec.Code, rec.Body.String())
	}
}
