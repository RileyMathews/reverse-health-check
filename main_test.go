package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseNextDue(t *testing.T) {
	now := time.Date(2026, 2, 6, 12, 0, 0, 0, time.UTC)

	t.Run("duration", func(t *testing.T) {
		due, err := parseNextDue("24h", now)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !due.Equal(now.Add(24 * time.Hour)) {
			t.Fatalf("expected %v, got %v", now.Add(24*time.Hour), due)
		}
	})

	t.Run("seconds", func(t *testing.T) {
		due, err := parseNextDue("3600", now)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !due.Equal(now.Add(3600 * time.Second)) {
			t.Fatalf("expected %v, got %v", now.Add(3600*time.Second), due)
		}
	})

	t.Run("rfc3339", func(t *testing.T) {
		ts := "2026-02-07T12:00:00Z"
		due, err := parseNextDue(ts, now)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		expected := time.Date(2026, 2, 7, 12, 0, 0, 0, time.UTC)
		if !due.Equal(expected) {
			t.Fatalf("expected %v, got %v", expected, due)
		}
	})

	t.Run("invalid", func(t *testing.T) {
		if _, err := parseNextDue("nope", now); err == nil {
			t.Fatalf("expected error")
		}
	})
}

func TestPostAndGet(t *testing.T) {
	store := NewStore(t.TempDir() + "/checkins.json")

	postReq := httptest.NewRequest(http.MethodPost, "/backup", strings.NewReader("10s"))
	postRec := httptest.NewRecorder()
	handlePost(postRec, postReq, store, "backup")

	if postRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", postRec.Code)
	}

	var item Checkin
	if err := json.Unmarshal(postRec.Body.Bytes(), &item); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}
	if item.Name != "backup" {
		t.Fatalf("expected name backup, got %q", item.Name)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/backup", nil)
	getRec := httptest.NewRecorder()
	handleGet(getRec, getReq, store, "backup")

	if getRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", getRec.Code)
	}
}

func TestOverdue(t *testing.T) {
	store := NewStore(t.TempDir() + "/checkins.json")
	_, err := store.Upsert("daily", time.Now().Add(-1*time.Second), time.Now().Add(-2*time.Second))
	if err != nil {
		t.Fatalf("failed to seed store: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/daily", nil)
	rec := httptest.NewRecorder()
	handleGet(rec, req, store, "daily")

	if rec.Code != http.StatusGone {
		t.Fatalf("expected 410, got %d", rec.Code)
	}
}
