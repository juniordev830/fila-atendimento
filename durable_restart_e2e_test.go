package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestDurableBinaryRestartsWithActiveDesk(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "fila-atendimento")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	buildCtx, cancelBuild := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancelBuild()
	if output, err := exec.CommandContext(buildCtx, "go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build queue binary: %v\n%s", err, output)
	}

	snapshot := filepath.Join(dir, "queue.json")
	first, stop := startQueueProcess(t, binary, snapshot, "0")
	const desk = "guiche-ficticio"
	first.issue(t, 1)
	first.issue(t, 2)
	called := Ticket{ID: 1, Status: "called", Desk: desk}
	var ticket Ticket
	first.request(t, http.MethodPost, "/call", `{"desk":"guiche-ficticio"}`, http.StatusOK, &ticket)
	if ticket != called {
		t.Fatalf("first call = %+v, want %+v", ticket, called)
	}

	var transferred Ticket
	first.request(t, http.MethodPost, "/transfer",
		`{"id":1,"source":"guiche-ficticio","destination":"guiche-destino"}`, http.StatusOK, &transferred)
	called.Desk = "guiche-destino"
	if transferred != called {
		t.Fatalf("transfer = %+v, want %+v", transferred, called)
	}
	before, err := os.ReadFile(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	var failure map[string]string
	first.request(t, http.MethodPost, "/requeue",
		`{"id":1,"expected_desk":"guiche-ficticio"}`, http.StatusConflict, &failure)
	if failure["erro"] != ErrDeskMismatch.Error() {
		t.Fatalf("stale desk error = %q", failure["erro"])
	}
	first.request(t, http.MethodPost, "/requeue",
		`{"id":1,"expected_desk":" "}`, http.StatusBadRequest, nil)
	first.request(t, http.MethodPost, "/tickets/batch",
		`{"actions":[{"op":"issue"},{"op":"requeue","id":1,"expected_desk":"guiche-ficticio"}]}`, http.StatusConflict, nil)
	waiting := Ticket{ID: 2, Status: "waiting"}
	first.expectTickets(t, called, waiting)
	var position map[string]int
	first.request(t, http.MethodGet, "/tickets/position?id=2", "", http.StatusOK, &position)
	if position["position"] != 1 {
		t.Fatalf("waiting ticket position = %d, want 1", position["position"])
	}
	after, err := os.ReadFile(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("rejected requests changed the persisted snapshot")
	}

	// The anonymous report is a read-only HTTP projection, even in durable mode.
	var anonymousBefore map[string]json.RawMessage
	first.request(t, http.MethodGet, "/reports/summary?counts_only=true", "", http.StatusOK, &anonymousBefore)
	if string(anonymousBefore["total"]) != "2" || string(anonymousBefore["active_desks_count"]) != "1" ||
		len(anonymousBefore) != 5 {
		t.Fatalf("anonymous summary before restart = %v", anonymousBefore)
	}
	for _, key := range []string{"from_id", "to_id", "active_desks"} {
		if _, ok := anonymousBefore[key]; ok {
			t.Fatalf("unexpected field %s", key)
		}
	}
	first.request(t, http.MethodGet, "/reports/summary?counts_only=true&counts_only=false", "", http.StatusBadRequest, nil)
	afterReport, err := os.ReadFile(snapshot)
	if err != nil || !bytes.Equal(afterReport, before) {
		t.Fatal("reports changed the persisted snapshot")
	}

	stop()
	restarted, _ := startQueueProcess(t, binary, snapshot, "1")
	var anonymousAfter map[string]json.RawMessage
	restarted.request(t, http.MethodGet, "/reports/summary?counts_only=true", "", http.StatusOK, &anonymousAfter)
	beforeJSON, _ := json.Marshal(anonymousBefore)
	afterJSON, _ := json.Marshal(anonymousAfter)
	if !bytes.Equal(beforeJSON, afterJSON) {
		t.Fatal("anonymous summary changed after restart")
	}

	restarted.expectTickets(t, called, waiting)
	restarted.request(t, http.MethodPost, "/call", `{"desk":"guiche-destino"}`, http.StatusConflict, nil)
	restarted.expectTickets(t, called, waiting)

	var returned Ticket
	restarted.request(t, http.MethodPost, "/requeue",
		`{"id":1,"expected_desk":" guiche-destino "}`, http.StatusOK, &returned)
	if want := (Ticket{ID: 1, Status: "waiting"}); returned != want {
		t.Fatalf("checked return = %+v, want %+v", returned, want)
	}
	restarted.expectTickets(t, returned, waiting)
	restarted.request(t, http.MethodPost, "/call", `{"desk":"guiche-destino"}`, http.StatusOK, &ticket)
	if ticket != called {
		t.Fatalf("call after return = %+v, want %+v", ticket, called)
	}
	completed := Ticket{ID: 1, Status: "completed", Desk: called.Desk}
	ticket = Ticket{}
	restarted.request(t, http.MethodPost, "/resolve",
		`{"id":1,"status":"completed","expected_desk":"guiche-destino"}`, http.StatusOK, &ticket)
	if ticket != completed {
		t.Fatalf("resolution = %+v, want %+v", ticket, completed)
	}
	restarted.issue(t, 3)
	restarted.expectTickets(t, completed, waiting, Ticket{ID: 3, Status: "waiting"})
}

type queueProcessClient struct {
	baseURL string
	token   string
	client  *http.Client
}

func startQueueProcess(t *testing.T, binary, snapshot, requireExisting string) (queueProcessClient, func()) {
	t.Helper()
	return startQueueProcessAttempt(t, binary, snapshot, requireExisting, 2)
}

func startQueueProcessAttempt(t *testing.T, binary, snapshot, requireExisting string, retries int) (queueProcessClient, func()) {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve a loopback port: %v", err)
	}
	addr := listener.Addr().String()
	startupToken := rand.Text() + "-" + rand.Text() + "-ABCDEFGHIJKL"
	lifetime, cancel := context.WithCancel(t.Context())
	cmd := exec.CommandContext(lifetime, binary)
	cmd.Env = append(os.Environ(), "ADDR="+addr, "API_TOKEN="+startupToken, "TLS_CERT_FILE=", "TLS_KEY_FILE=",
		"QUEUE_FILE="+snapshot, "QUEUE_REQUIRE_EXISTING="+requireExisting)
	cmd.WaitDelay = 2 * time.Second
	var logs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &logs, &logs
	// The binary binds itself; release the OS-assigned port immediately before Start.
	if err := listener.Close(); err != nil {
		cancel()
		t.Fatalf("release the loopback port: %v", err)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatalf("start queue binary: %v", err)
	}
	done := make(chan struct{})
	var exitErr error
	go func() {
		exitErr = cmd.Wait()
		close(done)
	}()
	transport := &http.Transport{}
	client := queueProcessClient{"http://" + addr, startupToken, &http.Client{
		Transport: transport,
		Timeout:   2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
	stop := func() {
		cancel()
		<-done
		transport.CloseIdleConnections()
	}
	t.Cleanup(stop)

	ready, cancelReady := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancelReady()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		// A successful protected read proves readiness with the fixture token,
		// unlike a public health check on a port another process might bind.
		result, err := client.do(ready, http.MethodGet, "/tickets", "")
		if err == nil {
			_ = result.Body.Close()
			if result.StatusCode == http.StatusOK {
				return client, stop
			}
		}
		select {
		case <-done:
			// Only retry an OS bind collision in the port handoff window.
			if retries > 0 && strings.Contains(logs.String(), syscall.EADDRINUSE.Error()) {
				stop()
				return startQueueProcessAttempt(t, binary, snapshot, requireExisting, retries-1)
			}
			t.Fatalf("queue binary exited before readiness: %v\n%s", exitErr, logs.String())
		case <-ready.Done():
			stop()
			t.Fatalf("queue binary did not become ready: %v\n%s", ready.Err(), logs.String())
		case <-ticker.C:
		}
	}
}

func (p queueProcessClient) do(ctx context.Context, method, path, body string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, p.baseURL+path, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	return p.client.Do(req)
}

func (p queueProcessClient) request(t *testing.T, method, path, body string, status int, out any) {
	t.Helper()
	response, err := p.do(t.Context(), method, path, body)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 16<<10))
	if err != nil {
		t.Fatalf("read %s %s: %v", method, path, err)
	}
	if response.StatusCode != status {
		t.Fatalf("%s %s = HTTP %d, want %d: %s", method, path, response.StatusCode, status, data)
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("decode %s %s: %v", method, path, err)
		}
	}
}

func (p queueProcessClient) issue(t *testing.T, id int) {
	t.Helper()
	var issued Ticket
	p.request(t, http.MethodPost, "/tickets", "", http.StatusCreated, &issued)
	if want := (Ticket{ID: id, Status: "waiting"}); issued != want {
		t.Fatalf("issued %+v, want %+v", issued, want)
	}
}

func (p queueProcessClient) expectTickets(t *testing.T, want ...Ticket) {
	t.Helper()
	var got []Ticket
	p.request(t, http.MethodGet, "/tickets", "", http.StatusOK, &got)
	if !slices.Equal(got, want) {
		t.Fatalf("tickets = %+v, want %+v", got, want)
	}
}
