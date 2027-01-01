package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// A loopback HTTP service is reachable from browsers on the same device.
// A foreign page must not issue tickets via cross-origin requests.
func TestCrossOriginBrowserWritesDoNotChangeQueue(t *testing.T) {
	for _, durable := range []bool{false, true} {
		name := "memory"
		if durable {
			name = "durable"
		}
		t.Run(name, func(t *testing.T) {
			q := NewQueue()
			path := filepath.Join(t.TempDir(), "queue.json")
			handler := secureHandler(q, "")
			var original []byte
			if durable {
				if err := q.SaveSnapshotFile(path); err != nil {
					t.Fatal(err)
				}
				var err error
				original, err = os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				handler = durableHandler(q, "", path)
			}
			cases := []struct{ name, origin, site string }{
				{"cross-site", "https://foreign.invalid", "cross-site"},
				{"same-site-but-other-origin", "http://127.0.0.1:9999", "same-site"},
				{"legacy-other-origin", "https://foreign.invalid", ""},
				{"opaque-origin", "null", ""},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/tickets", nil)
					if tc.origin != "" {
						req.Header.Set("Origin", tc.origin)
					}
					if tc.site != "" {
						req.Header.Set("Sec-Fetch-Site", tc.site)
					}
					reply := httptest.NewRecorder()
					handler.ServeHTTP(reply, req)
					if reply.Code != http.StatusForbidden || reply.Header().Get("Cache-Control") != "no-store" {
						t.Errorf("expected 403/no-store, got %d %v", reply.Code, reply.Header())
					}
					if len(q.Snapshot()) != 0 || q.nextID != 1 {
						t.Error("forbidden request changed queue")
					}
					if durable {
						got, err := os.ReadFile(path)
						if err != nil || !bytes.Equal(got, original) {
							t.Errorf("forbidden request changed snapshot: %v", err)
						}
					}
				})
			}
			for _, site := range []string{"", "same-origin"} {
				req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/tickets", nil)
				if site != "" {
					req.Header.Set("Sec-Fetch-Site", site)
					req.Header.Set("Origin", "http://127.0.0.1:8080")
				}
				reply := httptest.NewRecorder()
				handler.ServeHTTP(reply, req)
				if reply.Code != http.StatusCreated {
					t.Errorf("CLI/same-origin request was blocked: %d", reply.Code)
				}
			}
			req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/health", nil)
			req.Header.Set("Sec-Fetch-Site", "cross-site")
			reply := httptest.NewRecorder()
			handler.ServeHTTP(reply, req)
			if reply.Code != http.StatusOK {
				t.Errorf("safe health read blocked: %d", reply.Code)
			}
		})
	}
}

func TestDurableRejectsCrossOriginBeforeSnapshot(t *testing.T) {
	q := NewQueue()
	q.nextID = 0 // Staging would return 503 if attempted.
	handler := durableHandler(q, "fixture-token", filepath.Join(t.TempDir(), "queue.json"))
	for _, tc := range []struct {
		auth string
		want int
	}{{"", 401}, {"Bearer fixture-token", 403}} {
		req := httptest.NewRequest(http.MethodPost, "http://localhost:8080/tickets", nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		req.Header.Set("Origin", "https://foreign.invalid")
		if tc.auth != "" {
			req.Header.Set("Authorization", tc.auth)
		}
		reply := httptest.NewRecorder()
		handler.ServeHTTP(reply, req)
		if reply.Code != tc.want {
			t.Errorf("got %d, expected %d", reply.Code, tc.want)
		}
	}
}

func TestLocalHostHandlerRequiresLoopbackNames(t *testing.T) {
	q := NewQueue()
	handler := localHostHandler(secureHandler(q, ""))
	for _, tc := range []struct {
		host    string
		allowed bool
	}{
		{"127.0.0.1:8080", true}, {"localhost:8080", true},
		{"[::1]:8080", true}, {"localhost", true}, {"[::1]", true},
		{"127.0.0.1", true}, {"LOCALHOST", true},
		{"foreign.invalid:8080", false}, {"localhost.foreign.invalid", false},
		{"192.168.1.1", false}, {"", false}, {"127.0.0.1@foreign.invalid", false},
		{"[::2]", false},
	} {
		t.Run(tc.host, func(t *testing.T) {
			before := len(q.Snapshot())
			req := httptest.NewRequest(http.MethodPost, "/tickets", nil)
			req.Host = tc.host
			reply := httptest.NewRecorder()
			handler.ServeHTTP(reply, req)
			if tc.allowed {
				if reply.Code != http.StatusCreated || len(q.Snapshot()) != before+1 {
					t.Errorf("local host rejected: %d", reply.Code)
				}
			} else {
				if reply.Code != http.StatusForbidden || reply.Header().Get("Cache-Control") != "no-store" || len(q.Snapshot()) != before {
					t.Errorf("nonlocal host not safely rejected: %d", reply.Code)
				}
			}
		})
	}
}
