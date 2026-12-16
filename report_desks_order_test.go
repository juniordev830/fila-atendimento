package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDeskReportOrdersByVolumeBeforePagination(t *testing.T) {
	q := makeReportQueue(t)
	for _, desk := range []string{"Z", "Z", "Z", "Y", "Y"} {
		ticket := q.Issue()
		called, err := q.Call(desk)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := q.Resolve(called.ID, "completed"); err != nil {
			t.Fatalf("issue %d: %v", ticket.ID, err)
		}
	}
	h := secureHandler(q, "synthetic-token")
	for _, tc := range []struct {
		query string
		desk  string
		want  int
	}{
		{"", "A", 200},
		{"?sort=total&offset=0&limit=1", "Z", 200},
		{"?sort=total&offset=1&limit=1", "A", 200},
		{"?sort=total&offset=2&limit=1", "Y", 200},
		{"?sort=desk&limit=1", "A", 200},
		{"?sort=total&from_id=1&to_id=4&limit=1", "A", 200},
		{"?sort=", "", 400},
		{"?sort=other", "", 400},
		{"?sort=total&sort=desk", "", 400},
	} {
		t.Run(tc.query, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/reports/desks"+tc.query, nil)
			request.Header.Set("Authorization", "Bearer synthetic-token")
			response := httptest.NewRecorder()
			h.ServeHTTP(response, request)
			if response.Code != tc.want {
				t.Fatalf("status %d: %s", response.Code, response.Body)
			}
			if tc.want != 200 {
				return
			}
			var report DeskReportPage
			if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			if len(report.Items) == 0 || report.Items[0].Desk != tc.desk {
				t.Fatalf("expected %s, got %+v", tc.desk, report)
			}
		})
	}
}

// Absences are compared independently of the total number served.
func TestDeskReportOrdersByAbsenceBeforePagination(t *testing.T) {
	q := makeReportQueue(t)
	for _, desk := range []string{"Z", "Z", "Z", "Y", "Y", "X", "X"} {
		q.Issue()
		called, err := q.Call(desk)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := q.Resolve(called.ID, "absent"); err != nil {
			t.Fatal(err)
		}
	}
	h := secureHandler(q, "synthetic-token")
	for _, tc := range []struct {
		query  string
		desk   string
		absent int
		status int
	}{
		{"?sort=absent&limit=1", "Z", 3, 200},
		{"?sort=absent&offset=1&limit=1", "X", 2, 200},
		{"?sort=absent&offset=2&limit=1", "Y", 2, 200},
		{"?sort=absent&sort=absent", "", 0, 400},
	} {
		request := httptest.NewRequest(http.MethodGet, "/reports/desks"+tc.query, nil)
		request.Header.Set("Authorization", "Bearer synthetic-token")
		response := httptest.NewRecorder()
		h.ServeHTTP(response, request)
		if response.Code != tc.status {
			t.Fatalf("%s: status %d, body %s", tc.query, response.Code, response.Body)
		}
		if tc.status == 200 {
			var page DeskReportPage
			if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
			if len(page.Items) != 1 || page.Items[0].Desk != tc.desk || page.Items[0].Absent != tc.absent {
				t.Fatalf("%s: %+v", tc.query, page)
			}
		}
	}
}
