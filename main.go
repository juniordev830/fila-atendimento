package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type Ticket struct {
	ID     int    `json:"id"`
	Status string `json:"status"`
	Desk   string `json:"desk,omitempty"`
}

type Queue struct {
	mu     sync.Mutex
	nextID int
	items  []Ticket
}

func NewQueue() *Queue { return &Queue{nextID: 1} }

// Issue returns a zero ticket if the sequence is exhausted. HTTP handlers
// use issue directly so the failure can be returned explicitly.
func (q *Queue) Issue() Ticket {
	ticket, _ := q.issue()
	return ticket
}

func (q *Queue) issue() (Ticket, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.nextID == int(^uint(0)>>1) {
		return Ticket{}, ErrBatchIDOverflow
	}
	ticket := Ticket{ID: q.nextID, Status: "waiting"}
	q.items = append(q.items, ticket)
	q.nextID++
	return ticket, nil
}

var (
	ErrNoWaiting  = errors.New("nenhuma senha aguardando")
	ErrInvalidDesk = errors.New("guiche invalido: use ate 64 caracteres sem controles")
	ErrDeskBusy   = errors.New("guiche ja possui atendimento ativo")
	ErrNotCalled  = errors.New("senha nao esta em atendimento")
	ErrBadOutcome = errors.New("resultado deve ser completed ou absent")
)

func (q *Queue) Call(desk string) (Ticket, error) {
	desk = strings.TrimSpace(desk)
	if !validDeskName(desk) {
		return Ticket{}, ErrInvalidDesk
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, ticket := range q.items {
		if ticket.Status == "called" && ticket.Desk == desk {
			return Ticket{}, ErrDeskBusy
		}
	}
	for i := range q.items {
		if q.items[i].Status == "waiting" {
			q.items[i].Status = "called"
			q.items[i].Desk = desk
			return q.items[i], nil
		}
	}
	return Ticket{}, ErrNoWaiting
}

func (q *Queue) Resolve(id int, outcome string) (Ticket, error) {
	return q.resolve(id, outcome, nil)
}

func (q *Queue) resolve(id int, outcome string, expectedDesk *string) (Ticket, error) {
	desk, err := normalizeExpectedDesk(expectedDesk)
	if err != nil {
		return Ticket{}, err
	}
	if outcome != "completed" && outcome != "absent" {
		return Ticket{}, ErrBadOutcome
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	for i := range q.items {
		if q.items[i].ID == id {
			if q.items[i].Status != "called" {
				return Ticket{}, ErrNotCalled
			}
			if desk != "" && desk != q.items[i].Desk {
				return Ticket{}, ErrDeskMismatch
			}
			q.items[i].Status = outcome
			return q.items[i], nil
		}
	}
	return Ticket{}, ErrNotCalled
}

func (q *Queue) Snapshot() []Ticket {
	q.mu.Lock()
	defer q.mu.Unlock()
	items := make([]Ticket, len(q.items))
	copy(items, q.items)
	return items
}

func readObject(r *http.Request, out any) error {
	defer r.Body.Close()
	// Read one byte beyond the limit to distinguish oversized JSON from EOF.
	// A capped decoder alone may mistake truncated trailing content for EOF.
	body, err := io.ReadAll(io.LimitReader(r.Body, 2049))
	if err != nil {
		return err
	}
	if len(body) > 2048 {
		return errors.New("JSON excede 2048 bytes")
	}
	if err := rejectAmbiguousJSON(body); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("esperado um unico objeto JSON")
	}
	return nil
}

func respond(w http.ResponseWriter, code int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(data)
}

func badMethod(w http.ResponseWriter) {
	respond(w, http.StatusMethodNotAllowed, map[string]string{"erro": "metodo nao permitido"})
}

func newHandler(q *Queue) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet { badMethod(w); return }
		respond(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("/tickets", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			respond(w, http.StatusOK, q.Snapshot())
		case http.MethodPost:
			ticket, err := q.issue()
			if err != nil {
				respond(w, http.StatusServiceUnavailable, map[string]string{"erro": err.Error()})
				return
			}
			respond(w, http.StatusCreated, ticket)
		default:
			badMethod(w)
		}
	})
	mux.HandleFunc("/call", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost { badMethod(w); return }
		var input struct { Desk string `json:"desk"` }
		if err := readObject(r, &input); err != nil {
			respond(w, http.StatusBadRequest, map[string]string{"erro": "JSON invalido"}); return
		}
		ticket, err := q.Call(input.Desk)
		if err != nil {
			code := http.StatusConflict
			if errors.Is(err, ErrInvalidDesk) { code = http.StatusBadRequest }
			respond(w, code, map[string]string{"erro": err.Error()}); return
		}
		respond(w, http.StatusOK, ticket)
	})
	mux.HandleFunc("/resolve", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost { badMethod(w); return }
		var input struct {
			ID           int     `json:"id"`
			Status       string  `json:"status"`
			ExpectedDesk *string `json:"expected_desk"`
		}
		if err := readObject(r, &input); err != nil {
			respond(w, http.StatusBadRequest, map[string]string{"erro": "JSON invalido"}); return
		}
		ticket, err := q.resolve(input.ID, input.Status, input.ExpectedDesk)
		if err != nil {
			code := http.StatusConflict
			if errors.Is(err, ErrBadOutcome) || errors.Is(err, ErrInvalidDesk) || input.ID <= 0 { code = http.StatusBadRequest }
			respond(w, code, map[string]string{"erro": err.Error()}); return
		}
		respond(w, http.StatusOK, ticket)
	})
	return withAdvancedRoutes(q, mux)
}

func newHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr: addr, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second,
		MaxHeaderBytes: 64 << 10,
	}
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--check-snapshot" {
		os.Exit(checkSnapshotCommand(os.Args[2:], os.Stdout, os.Stderr))
	}
	addr := os.Getenv("ADDR")
	if addr == "" { addr = "127.0.0.1:8080" }
	token := os.Getenv("API_TOKEN")
	certFile, keyFile := os.Getenv("TLS_CERT_FILE"), os.Getenv("TLS_KEY_FILE")
	if err := validateAPIToken(token); err != nil { log.Fatal(err) }
	if err := validateBindAddress(addr, token); err != nil { log.Fatal(err) }
	if err := validateTLSConfig(addr, certFile, keyFile); err != nil { log.Fatal(err) }

	queue := NewQueue()
	handler := secureHandler(queue, token)
	path, requireExisting := os.Getenv("QUEUE_FILE"), os.Getenv("QUEUE_REQUIRE_EXISTING")
	if path != "" || (requireExisting != "" && requireExisting != "0") {
		var err error
		queue, err = openStartupQueue(path, requireExisting)
		if err != nil { log.Fatal(err) }
		handler = durableHandler(queue, token, path)
		log.Print("persistencia ativada: operacoes confirmadas somente apos salvar snapshot")
	}
	if token == "" {
		handler = localHostHandler(handler)
	}
	server := newHTTPServer(addr, handler)
	if certFile != "" {
		fmt.Printf("Fila de Atendimento em https://%s\n", addr)
		log.Fatal(server.ListenAndServeTLS(certFile, keyFile))
	}
	fmt.Printf("Fila de Atendimento em http://%s\n", addr)
	log.Fatal(server.ListenAndServe())
}
