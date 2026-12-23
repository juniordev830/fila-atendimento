package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSummaryFiltersByCurrentDesk(t *testing.T) {
	h := secureHandler(makeReportQueue(t), "synthetic-token")
	for _, tc := range []struct {
		query                   string
		status, total, finished int
		percent                 float64
	}{
		{"?desk=%20A%20", 200, 2, 1, 100}, {"?desk=B", 200, 1, 1, 0},
		{"?desk=A&from_id=2&to_id=4", 200, 1, 0, 0}, {"?desk=M", 200, 0, 0, 0},
		{"?desk=", 400, 0, 0, 0}, {"?desk=A&desk=B", 400, 0, 0, 0},
		{"", 200, 6, 2, 50},
	} {
		t.Run(tc.query, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/reports/summary"+tc.query, nil)
			req.Header.Set("Authorization", "Bearer synthetic-token")
			res := httptest.NewRecorder()
			h.ServeHTTP(res, req)
			if res.Code != tc.status {
				t.Fatalf("status %d: %s", res.Code, res.Body)
			}
			if res.Code == 200 {
				var got QueueReport
				if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				if got.Total != tc.total || got.Finished != tc.finished || got.CompletionPercent != tc.percent {
					t.Fatalf("summary %+v", got)
				}
			}
		})
	}
}

func TestSummaryCountsOnly(t *testing.T) {
	h := secureHandler(makeReportQueue(t), "synthetic-token")
	for _, tc := range []struct {
		query       string
		code, total int
	}{
		{"?counts_only=true", 200, 6},
		{"?counts_only=true&desk=A&from_id=2&to_id=4", 200, 1},
		{"?counts_only=true&desk=M", 200, 0},
		{"?counts_only=", 400, 0},
		{"?counts_only=yes", 400, 0},
		{"?counts_only=true&counts_only=false", 400, 0},
		{"?counts_only=false", 200, 6},
	} {
		req := httptest.NewRequest(http.MethodGet, "/reports/summary"+tc.query, nil)
		req.Header.Set("Authorization", "Bearer synthetic-token")
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != tc.code {
			t.Fatalf("%s: status %d", tc.query, res.Code)
		}
		if tc.code != 200 {
			continue
		}
		var got map[string]json.RawMessage
		if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		var total int
		if err := json.Unmarshal(got["total"], &total); err != nil || total != tc.total {
			t.Fatalf("total %s: %s", tc.query, res.Body)
		}
		if tc.query == "?counts_only=false" {
			if _, ok := got["active_desks"]; !ok {
				t.Fatal("legacy fields missing")
			}
			continue
		}
		for _, key := range []string{"from_id", "to_id", "active_desks"} {
			if _, ok := got[key]; ok {
				t.Fatalf("unexpected field %s", key)
			}
		}
		for _, key := range []string{"counts", "finished", "completion_percent", "active_desks_count"} {
			if _, ok := got[key]; !ok {
				t.Fatalf("missing field %s", key)
			}
		}
		var active int
		if err := json.Unmarshal(got["active_desks_count"], &active); err != nil {
			t.Fatal(err)
		}
		expected := 1
		if tc.total == 0 {
			expected = 0
		}
		if active != expected {
			t.Fatalf("active desk count: %d want %d", active, expected)
		}
		if res.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("missing no-store")
		}
	}
}
