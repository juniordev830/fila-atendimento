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
