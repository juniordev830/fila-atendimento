package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestDurableAuthenticationBeforeSnapshot(t *testing.T) {
	q := NewQueue()
	// An invalid internal counter deliberately makes staging fail.
	// Unauthorized callers must never discover whether the snapshot is valid.
	q.nextID = 0
	handler := durableHandler(q, "fixture-token", filepath.Join(t.TempDir(), "queue.json"))
	for _, token := range []string{"", "wrong-token"} {
		reply := persistentRequest(handler, http.MethodPost, "/tickets", "", token)
		if reply.Code != http.StatusUnauthorized || reply.Header().Get("WWW-Authenticate") != "Bearer" || reply.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("unauthenticated: HTTP %d, headers %v", reply.Code, reply.Header())
		}
	}
	request := httptest.NewRequest(http.MethodPost, "/tickets", nil)
	request.Header.Add("Authorization", "Bearer fixture-token")
	request.Header.Add("Authorization", "Bearer fixture-token")
	reply := httptest.NewRecorder()
	handler.ServeHTTP(reply, request)
	if reply.Code != http.StatusUnauthorized {
		t.Errorf("duplicate credentials: HTTP %d", reply.Code)
	}
	authorized := persistentRequest(handler, http.MethodPost, "/tickets", "", "fixture-token")
	if authorized.Code != http.StatusServiceUnavailable {
		t.Errorf("authorized staging error: HTTP %d", authorized.Code)
	}
	if persistentRequest(handler, http.MethodGet, "/health", "", "").Code != http.StatusOK {
		t.Error("public health probe must remain available")
	}
}
