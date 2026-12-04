package main

import (
	"math"
	"testing"
)

func TestPageWithoutFilterKeepsTotalsAndReturnsIndependentCopy(t *testing.T) {
	q := NewQueue()
	for range 7 {
		q.Issue()
	}
	for _, tc := range []struct {
		offset int
		first  int
		count  int
	}{
		{0, 1, 3}, {3, 4, 3}, {6, 7, 1}, {7, 0, 0}, {math.MaxInt, 0, 0},
	} {
		page, err := q.Page("", tc.offset, 3)
		if err != nil {
			t.Fatal(err)
		}
		tickets := page["items"].([]Ticket)
		if tickets == nil || len(tickets) != tc.count || page["total"] != 7 ||
			page["offset"] != tc.offset || page["limit"] != 3 || page["status"] != "" {
			t.Fatalf("offset %d: %+v", tc.offset, page)
		}
		if len(tickets) == 0 {
			continue
		}
		if tickets[0].ID != tc.first {
			t.Fatalf("offset %d: primeiro ID %d", tc.offset, tickets[0].ID)
		}
		tickets[0].Status = "cancelled"
		if got := q.Snapshot()[tc.offset].Status; got != "waiting" {
			t.Fatalf("alterar a página alterou a fila: %s", got)
		}
	}
}

func BenchmarkPageWithoutFilter(b *testing.B) {
	q := NewQueue()
	for range 100_000 {
		q.Issue()
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		page, err := q.Page("", 80_000, 20)
		if err != nil || len(page["items"].([]Ticket)) != 20 {
			b.Fatalf("página inválida: %v", err)
		}
	}
}
