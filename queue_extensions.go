package main

import (
    "bytes"
    "encoding/json"
    "errors"
    "fmt"
    "io"
    "net/http"
    "net/url"
    "sort"
    "strconv"
    "strings"
)

var (
    ErrTicketMissing = errors.New("senha inexistente")
    ErrNotWaiting = errors.New("senha nao esta aguardando")
    ErrDeskMismatch = errors.New("senha nao pertence ao guiche informado")
    ErrSameDesk = errors.New("guiches de origem e destino devem ser diferentes")
    ErrInvalidPage = errors.New("paginacao invalida")
    ErrInvalidStatus = errors.New("status de filtro invalido")
)

func validStatus(status string) bool {
    switch status {
    case "waiting", "called", "completed", "absent", "cancelled":
        return true
    }
    return false
}

// Cancel removes only a waiting ticket. IDs remain monotonically increasing.
func (q *Queue) Cancel(id int) (Ticket, error) {
    q.mu.Lock()
    defer q.mu.Unlock()
    for i := range q.items {
        if q.items[i].ID == id {
            if q.items[i].Status != "waiting" {
                return Ticket{}, ErrNotWaiting
            }
            q.items[i].Status = "cancelled"
            return q.items[i], nil
        }
    }
    return Ticket{}, ErrTicketMissing
}

// Requeue returns a called ticket to the waiting queue, freeing its desk.
// Original issuance order is preserved because tickets remain ordered by ID.
func (q *Queue) Requeue(id int) (Ticket, error) {
    return q.requeue(id, nil)
}

func (q *Queue) requeue(id int, expectedDesk *string) (Ticket, error) {
    desk, err := normalizeExpectedDesk(expectedDesk)
    if err != nil {
        return Ticket{}, err
    }
    q.mu.Lock()
    defer q.mu.Unlock()
    for i := range q.items {
        if q.items[i].ID == id {
            if q.items[i].Status != "called" {
                return Ticket{}, ErrNotCalled
            }
            if desk != "" && q.items[i].Desk != desk {
                return Ticket{}, ErrDeskMismatch
            }
            q.items[i].Status = "waiting"
            q.items[i].Desk = ""
            return q.items[i], nil
        }
    }
    return Ticket{}, ErrTicketMissing
}

// Transfer changes the desk of an active ticket atomically.
func (q *Queue) Transfer(id int, source, destination string) (Ticket, error) {
    source, destination = strings.TrimSpace(source), strings.TrimSpace(destination)
    if !validDeskName(source) || !validDeskName(destination) {
        return Ticket{}, ErrInvalidDesk
    }
    if source == destination {
        return Ticket{}, ErrSameDesk
    }
    q.mu.Lock()
    defer q.mu.Unlock()
    index := -1
    for i := range q.items {
        ticket := q.items[i]
        if ticket.Status == "called" && ticket.Desk == destination {
            return Ticket{}, ErrDeskBusy
        }
        if ticket.ID == id {
            index = i
        }
    }
    if index < 0 {
        return Ticket{}, ErrTicketMissing
    }
    if q.items[index].Status != "called" {
        return Ticket{}, ErrNotCalled
    }
    if q.items[index].Desk != source {
        return Ticket{}, ErrDeskMismatch
    }
    q.items[index].Desk = destination
    return q.items[index], nil
}

// Position reports a 1-based position among waiting tickets.
func (q *Queue) Position(id int) (int, error) {
    q.mu.Lock()
    defer q.mu.Unlock()
    position := 0
    for _, ticket := range q.items {
        if ticket.Status == "waiting" {
            position++
        }
        if ticket.ID == id {
            if ticket.Status != "waiting" {
                return 0, ErrNotWaiting
            }
            return position, nil
        }
    }
    return 0, ErrTicketMissing
}

func (q *Queue) Stats() map[string]any {
    q.mu.Lock()
    defer q.mu.Unlock()
    counts := map[string]int{
        "waiting": 0, "called": 0, "completed": 0, "absent": 0, "cancelled": 0,
    }
    desks := make([]string, 0)
    for _, ticket := range q.items {
        counts[ticket.Status]++
        if ticket.Status == "called" {
            desks = append(desks, ticket.Desk)
        }
    }
    sort.Strings(desks)
    return map[string]any{
        "total": len(q.items),
        "next_id": q.nextID,
        "counts": counts,
        "active_desks": desks,
    }
}

// Page limits result sizes to prevent unbounded HTTP responses.
func (q *Queue) Page(status string, offset, limit int) (map[string]any, error) {
    return q.pageByDesk(status, "", offset, limit)
}

func (q *Queue) pageByDesk(status, desk string, offset, limit int) (map[string]any, error) {
    if status != "" && !validStatus(status) {
        return nil, ErrInvalidStatus
    }
    if offset < 0 || limit < 1 || limit > 100 {
        return nil, ErrInvalidPage
    }
    q.mu.Lock()
    defer q.mu.Unlock()
    items := make([]Ticket, 0, limit)
    total := 0
    if status == "" && desk == "" {
        // With no filter the total is already known and only the page is copied.
        total = len(q.items)
        if offset < total {
            end := offset + min(limit, total-offset)
            items = append(items, q.items[offset:end]...)
        }
    } else {
        for _, ticket := range q.items {
            if (status != "" && ticket.Status != status) || (desk != "" && ticket.Desk != desk) {
                continue
            }
            if total >= offset && len(items) < limit {
                items = append(items, ticket)
            }
            total++
        }
    }
    return map[string]any{
        "items": items, "total": total, "offset": offset,
        "limit": limit, "status": status,
    }, nil
}

const (
    maxSnapshotTickets = 100_000
    maxSnapshotBytes = 5 * 1024 * 1024
)

var errSnapshotTooLarge = errors.New("snapshot excede 5 MiB")

// ExportSnapshot emits a portable, versioned snapshot with the next ID.
func (q *Queue) ExportSnapshot() ([]byte, error) {
    q.mu.Lock()
    defer q.mu.Unlock()
    // Never write a counter that RestoreQueue would reject on restart.
    if q.nextID < 1 {
        return nil, errors.New("sequencia de senhas invalida para snapshot")
    }
    if len(q.items) > maxSnapshotTickets {
        return nil, errors.New("snapshot excede 100000 senhas")
    }
    data, err := json.Marshal(map[string]any{
        "version": 1, "next_id": q.nextID, "tickets": q.items,
    })
    if err != nil {
        return nil, err
    }
    if len(data) > maxSnapshotBytes {
        return nil, errSnapshotTooLarge
    }
    return data, nil
}

// RestoreQueue rejects malformed or inconsistent snapshots before exposing state.
func RestoreQueue(data []byte) (*Queue, error) {
    if len(data) > maxSnapshotBytes {
        return nil, errSnapshotTooLarge
    }
    if err := rejectAmbiguousJSON(data); err != nil {
        return nil, fmt.Errorf("snapshot invalido: %w", err)
    }
    return decodeSnapshot(data)
}

// decodeSnapshot parses canonical snapshots generated by ExportSnapshot as
// well as external snapshots after RestoreQueue's ambiguity checks.
func decodeSnapshot(data []byte) (*Queue, error) {
    if len(data) > maxSnapshotBytes {
        return nil, errSnapshotTooLarge
    }
    var envelope struct {
        Version int `json:"version"`
        NextID int `json:"next_id"`
        Tickets []Ticket `json:"tickets"`
    }
    decoder := json.NewDecoder(bytes.NewReader(data))
    decoder.DisallowUnknownFields()
    if err := decoder.Decode(&envelope); err != nil {
        return nil, fmt.Errorf("snapshot invalido: %w", err)
    }
    var extra any
    if err := decoder.Decode(&extra); err != io.EOF {
        return nil, errors.New("snapshot contem dados extras")
    }
    if envelope.Version != 1 || envelope.NextID < 1 || len(envelope.Tickets) > maxSnapshotTickets {
        return nil, errors.New("metadados de snapshot invalidos")
    }
    activeDesks := make(map[string]bool)
    previousID := 0
    for _, ticket := range envelope.Tickets {
        if ticket.ID <= previousID || ticket.ID >= envelope.NextID || !validStatus(ticket.Status) {
            return nil, errors.New("ordem, identificador ou status de senha invalido")
        }
        if ticket.Status == "called" || ticket.Status == "completed" || ticket.Status == "absent" {
            if !validDeskName(ticket.Desk) || strings.TrimSpace(ticket.Desk) != ticket.Desk {
                return nil, errors.New("guiche do snapshot invalido")
            }
            if ticket.Status == "called" {
                if activeDesks[ticket.Desk] {
                    return nil, errors.New("guiche ativo duplicado")
                }
                activeDesks[ticket.Desk] = true
            }
        } else if ticket.Desk != "" {
            return nil, errors.New("senha sem atendimento nao pode ocupar guiche")
        }
        previousID = ticket.ID
    }
    return &Queue{nextID: envelope.NextID, items: append([]Ticket(nil), envelope.Tickets...)}, nil
}

func parsePageQuery(r *http.Request) (string, int, int, error) {
    query, err := url.ParseQuery(r.URL.RawQuery)
    if err != nil { return "", 0, 0, ErrInvalidPage }
    for key := range query {
        if key != "status" && key != "offset" && key != "limit" && key != "desk" {
            return "", 0, 0, ErrInvalidPage
        }
        if len(query[key]) != 1 {
            return "", 0, 0, ErrInvalidPage
        }
    }
    if query.Has("desk") && !validDeskName(strings.TrimSpace(query.Get("desk"))) {
        return "", 0, 0, ErrInvalidDesk
    }
    status, offset, limit := query.Get("status"), 0, 20
    if raw := query.Get("offset"); raw != "" {
        parsed, err := strconv.Atoi(raw)
        if err != nil || raw != strconv.Itoa(parsed) { return "", 0, 0, ErrInvalidPage }
        offset = parsed
    }
    if raw := query.Get("limit"); raw != "" {
        parsed, err := strconv.Atoi(raw)
        if err != nil || raw != strconv.Itoa(parsed) { return "", 0, 0, ErrInvalidPage }
        limit = parsed
    }
    if offset < 0 || limit < 1 || limit > 100 ||
        (query.Has("offset") && query.Get("offset") == "") ||
        (query.Has("limit") && query.Get("limit") == "") {
        return "", 0, 0, ErrInvalidPage
    }
    return status, offset, limit, nil
}

// Lookup returns a snapshot of one ticket. Queue IDs are kept in ascending order.
func (q *Queue) Lookup(id int) (Ticket, bool) {
    q.mu.Lock()
    defer q.mu.Unlock()
    index := sort.Search(len(q.items), func(i int) bool { return q.items[i].ID >= id })
    if index == len(q.items) || q.items[index].ID != id {
        return Ticket{}, false
    }
    return q.items[index], true
}

func withAdvancedRoutes(q *Queue, mux *http.ServeMux) http.Handler {
    mux.HandleFunc("/tickets/{id}", func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
            badMethod(w)
            return
        }
        rawID := r.PathValue("id")
        id, err := strconv.Atoi(rawID)
        if err != nil || id < 1 || strconv.Itoa(id) != rawID {
            respond(w, http.StatusBadRequest, map[string]string{"erro": "id invalido"})
            return
        }
        ticket, ok := q.Lookup(id)
        if !ok {
            respond(w, http.StatusNotFound, map[string]string{"erro": ErrTicketMissing.Error()})
            return
        }
        respond(w, http.StatusOK, ticket)
    })
    mux.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet { badMethod(w); return }
        respond(w, http.StatusOK, q.Stats())
    })
    mux.HandleFunc("/tickets/search", func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet { badMethod(w); return }
        status, offset, limit, err := parsePageQuery(r)
        if err != nil {
            respond(w, http.StatusBadRequest, map[string]string{"erro": err.Error()}); return
        }
        page, err := q.pageByDesk(status, strings.TrimSpace(r.URL.Query().Get("desk")), offset, limit)
        if err != nil {
            respond(w, http.StatusBadRequest, map[string]string{"erro": err.Error()}); return
        }
        respond(w, http.StatusOK, page)
    })
    mux.HandleFunc("/tickets/position", func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet { badMethod(w); return }
        query, err := url.ParseQuery(r.URL.RawQuery)
        ids := query["id"]
        if err != nil || len(query) != 1 || len(ids) != 1 {
            respond(w, http.StatusBadRequest, map[string]string{"erro": "id invalido"}); return
        }
        id, err := strconv.Atoi(ids[0])
        if err != nil || id < 1 || strconv.Itoa(id) != ids[0] {
            respond(w, http.StatusBadRequest, map[string]string{"erro": "id invalido"}); return
        }
        position, err := q.Position(id)
        if err != nil {
            respond(w, http.StatusConflict, map[string]string{"erro": err.Error()}); return
        }
        respond(w, http.StatusOK, map[string]int{"id": id, "position": position})
    })
    mux.HandleFunc("/cancel", func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost { badMethod(w); return }
        var input struct { ID int `json:"id"` }
        if err := readObject(r, &input); err != nil || input.ID < 1 {
            respond(w, http.StatusBadRequest, map[string]string{"erro": "id ou JSON invalido"}); return
        }
        ticket, err := q.Cancel(input.ID)
        if err != nil {
            respond(w, http.StatusConflict, map[string]string{"erro": err.Error()}); return
        }
        respond(w, http.StatusOK, ticket)
    })
    mux.HandleFunc("/requeue", func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost { badMethod(w); return }
        var input struct {
            ID int `json:"id"`
            ExpectedDesk *string `json:"expected_desk"`
        }
        if err := readObject(r, &input); err != nil || input.ID < 1 {
            respond(w, http.StatusBadRequest, map[string]string{"erro": "id ou JSON invalido"}); return
        }
        ticket, err := q.requeue(input.ID, input.ExpectedDesk)
        if err != nil {
            code := http.StatusConflict
            if errors.Is(err, ErrInvalidDesk) { code = http.StatusBadRequest }
            respond(w, code, map[string]string{"erro": err.Error()}); return
        }
        respond(w, http.StatusOK, ticket)
    })
    mux.HandleFunc("/transfer", func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost { badMethod(w); return }
        var input struct {
            ID int `json:"id"`
            Source string `json:"source"`
            Destination string `json:"destination"`
        }
        if err := readObject(r, &input); err != nil || input.ID < 1 || strings.TrimSpace(input.Source) == "" || strings.TrimSpace(input.Destination) == "" {
            respond(w, http.StatusBadRequest, map[string]string{"erro": "campos ou JSON invalidos"}); return
        }
        ticket, err := q.Transfer(input.ID, input.Source, input.Destination)
        if err != nil {
            code := http.StatusConflict
            if errors.Is(err, ErrInvalidDesk) { code = http.StatusBadRequest }
            respond(w, code, map[string]string{"erro": err.Error()}); return
        }
        respond(w, http.StatusOK, ticket)
    })
    mux.HandleFunc("/export", func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet { badMethod(w); return }
        data, err := q.ExportSnapshot()
        if errors.Is(err, errSnapshotTooLarge) {
            respond(w, http.StatusUnprocessableEntity, map[string]string{"erro": err.Error()}); return
        }
        if err != nil {
            respond(w, http.StatusInternalServerError, map[string]string{"erro": "erro ao exportar"}); return
        }
        w.Header().Set("Content-Type", "application/json; charset=utf-8")
        w.Header().Set("Cache-Control", "no-store")
        w.WriteHeader(http.StatusOK)
        _, _ = w.Write(data)
    })
    registerReportRoutes(q, mux)
    registerBatchRoutes(q, mux)
    return mux
}
