package main

import (
	"encoding/csv"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// summaryCSV exports fixed status totals only, without ticket IDs, desk
// identifiers, or range metadata. Counts are calculated by the existing
// bounded, consistent report snapshot and include zero-count statuses.
func (q *Queue) summaryCSV(fromID, toID int, desk string) (string, error) {
	report, err := q.report(fromID, toID, desk)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	writer := csv.NewWriter(&b)
	if err := writer.Write([]string{"status", "count"}); err != nil {
		return "", err
	}
	for _, status := range []string{"waiting", "called", "completed", "absent", "cancelled"} {
		if err := writer.Write([]string{status, strconv.Itoa(report.Counts[status])}); err != nil {
			return "", err
		}
	}
	writer.Flush()
	return b.String(), writer.Error()
}

func registerSummaryCSV(q *Queue, mux *http.ServeMux) {
	mux.HandleFunc("/reports/summary.csv", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			badMethod(w)
			return
		}
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			respond(w, http.StatusBadRequest, map[string]string{"erro": ErrReportRange.Error()})
			return
		}
		desk, err := reportDeskFilter(query)
		if err != nil {
			respond(w, http.StatusBadRequest, map[string]string{"erro": err.Error()})
			return
		}
		params, err := reportQueryValues(query)
		if err != nil {
			respond(w, http.StatusBadRequest, map[string]string{"erro": err.Error()})
			return
		}
		data, err := q.summaryCSV(params["from_id"], params["to_id"], desk)
		if err != nil {
			respond(w, http.StatusUnprocessableEntity, map[string]string{"erro": err.Error()})
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Disposition", "attachment; filename=\"fila-resumo.csv\"")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(data))
	})
}
