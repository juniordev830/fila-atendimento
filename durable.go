package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync"
)

// openDurableQueue restores the last committed state. A corrupt or unreadable
// snapshot is fatal: silently starting at ticket 1 could issue duplicate IDs.
func openDurableQueue(path string) (*Queue, error) {
	if path == "" {
		return nil, errors.New("QUEUE_FILE obrigatorio para o modo duravel")
	}
	queue, err := LoadSnapshotFile(path)
	if err == nil {
		return queue, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("recuperar fila persistida: %w", err)
	}
	queue = NewQueue()
	if err := queue.SaveSnapshotFile(path); err != nil {
		return nil, fmt.Errorf("inicializar fila persistida: %w", err)
	}
	return queue, nil
}

// openStartupQueue keeps first-run initialization as the default. A deployed
// queue can instead require an existing snapshot and refuse to reuse IDs.
func openStartupQueue(path, requireExisting string) (*Queue, error) {
	switch requireExisting {
	case "", "0":
		return openDurableQueue(path)
	case "1":
		if path == "" {
			return nil, errors.New("QUEUE_REQUIRE_EXISTING=1 exige QUEUE_FILE")
		}
		queue, err := LoadSnapshotFile(path)
		if err != nil {
			return nil, fmt.Errorf("QUEUE_REQUIRE_EXISTING=1: recuperar snapshot existente: %w", err)
		}
		return queue, nil
	default:
		return nil, errors.New("QUEUE_REQUIRE_EXISTING deve ser 0 ou 1")
	}
}

// changedQueueState compares the staged result to the published snapshot.
// The caller serializes writes and staged is not accessible to other requests.
func changedQueueState(live, staged *Queue) bool {
	live.mu.Lock()
	defer live.mu.Unlock()
	return live.nextID != staged.nextID || !slices.Equal(live.items, staged.items)
}

// durableHandler stages every POST on a private copy. It publishes a state
// change only after the snapshot was atomically written and synced. The write
// lock serializes concurrent requests (including batch operations) in one process.
// Run a single server instance per QUEUE_FILE; cross-process locking is not
// implemented.
func durableHandler(queue *Queue, token, path string) http.Handler {
	var writes sync.Mutex
	readHandler := newHandler(queue)

	stagingHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			readHandler.ServeHTTP(w, r)
			return
		}
		writes.Lock()
		defer writes.Unlock()

		before, err := queue.ExportSnapshot()
		if err != nil {
			respond(w, http.StatusServiceUnavailable, map[string]string{"erro": "fila indisponivel"})
			return
		}
		// ExportSnapshot emits unique fields and valid UTF-8. External backups
		// still go through RestoreQueue before they can become live state.
		staged, err := decodeSnapshot(before)
		if err != nil {
			respond(w, http.StatusServiceUnavailable, map[string]string{"erro": "estado da fila invalido"})
			return
		}

		recorder := httptest.NewRecorder()
		newHandler(staged).ServeHTTP(recorder, r)
		if recorder.Code >= 200 && recorder.Code < 300 && changedQueueState(queue, staged) {
			if err := staged.SaveSnapshotFile(path); err != nil {
				respond(w, http.StatusServiceUnavailable, map[string]string{"erro": "falha ao persistir a operacao"})
				return
			}
			queue.mu.Lock()
			queue.nextID = staged.nextID
			queue.items = append([]Ticket(nil), staged.items...)
			queue.mu.Unlock()
		}

		for key, values := range recorder.Header() {
			for _, value := range values {
				w.Header().Add(key, value)
			}
		}
		w.WriteHeader(recorder.Code)
		_, _ = w.Write(recorder.Body.Bytes())
	})
	return authorizeHandler(protectBrowserWrites(stagingHandler), token)
}
