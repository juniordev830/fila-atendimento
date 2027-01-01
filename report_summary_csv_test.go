package main

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestSummaryCSV(t *testing.T) {
	q := makeReportQueue(t)
	h := secureHandler(q, "synthetic-token")
	before := q.Snapshot()
	for _, tc := range []struct {
		query, want string
		code        int
	}{
		{"", "status,count\nwaiting,2\ncalled,1\ncompleted,1\nabsent,1\ncancelled,1\n", 200},
		{"?desk=%20A%20", "status,count\nwaiting,0\ncalled,1\ncompleted,1\nabsent,0\ncancelled,0\n", 200},
		{"?from_id=4&to_id=5", "status,count\nwaiting,1\ncalled,1\ncompleted,0\nabsent,0\ncancelled,0\n", 200},
		{"?desk=A&from_id=2&to_id=4", "status,count\nwaiting,0\ncalled,1\ncompleted,0\nabsent,0\ncancelled,0\n", 200},
		{"?desk=Z", "status,count\nwaiting,0\ncalled,0\ncompleted,0\nabsent,0\ncancelled,0\n", 200},
		{"?desk=A&desk=B", "", 400},
		{"?desk=", "", 400},
		{"?desk=%ZZ", "", 400},
		{"?from_id=4&to_id=3", "", 400},
		{"?from_id=1&from_id=2", "", 400},
		{"?status=waiting", "", 400},
	} {
		t.Run(tc.query, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/reports/summary.csv"+tc.query, nil)
			req.Header.Set("Authorization", "Bearer synthetic-token")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.code {
				t.Fatalf("status %d: %s", rec.Code, rec.Body)
			}
			if tc.code == 200 {
				if rec.Body.String() != tc.want || rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Content-Type") != "text/csv; charset=utf-8" || rec.Header().Get("Content-Disposition") != "attachment; filename=\"fila-resumo.csv\"" {
					t.Fatalf("response %s headers %v", rec.Body, rec.Header())
				}
			} else if rec.Header().Get("Content-Disposition") != "" {
				t.Fatal("invalid response downloaded")
			}
		})
	}
	req := httptest.NewRequest(http.MethodGet, "/reports/summary.csv", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("unauthenticated: %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodPost, "/reports/summary.csv", nil)
	req.Header.Set("Authorization", "Bearer synthetic-token")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 405 {
		t.Fatalf("POST: %d", rec.Code)
	}
	if !reflect.DeepEqual(before, q.Snapshot()) {
		t.Fatal("summary mutated queue")
	}
}

func TestSummaryCSVLimits(t *testing.T) {
	q := NewQueue()
	for i := 0; i < 10001; i++ {
		q.Issue()
	}
	h := newHandler(q)
	for _, tc := range []struct {
		path string
		code int
	}{
		{"?desk=Z", 422}, {"?to_id=10000", 200}, {"?from_id=2&to_id=10001", 200},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/reports/summary.csv"+tc.path, nil))
		if rec.Code != tc.code {
			t.Fatalf("%s got %d want %d", tc.path, rec.Code, tc.code)
		}
		if tc.code == 200 && rec.Body.String() != "status,count\nwaiting,10000\ncalled,0\ncompleted,0\nabsent,0\ncancelled,0\n" {
			t.Fatal(rec.Body.String())
		}
	}
}
