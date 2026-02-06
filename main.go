package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Checkin struct {
	Name      string    `json:"name"`
	NextDue   time.Time `json:"next_due"`
	LastSeen  time.Time `json:"last_seen"`
	CreatedAt time.Time `json:"created_at"`
}

type Store struct {
	mu     sync.RWMutex
	path   string
	items  map[string]Checkin
	loaded bool
}

func NewStore(path string) *Store {
	return &Store{path: path, items: make(map[string]Checkin)}
}

func (s *Store) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loaded {
		return nil
	}
	file, err := os.Open(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.loaded = true
			return nil
		}
		return err
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	if err := decoder.Decode(&s.items); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	s.loaded = true
	return nil
}

func (s *Store) Save() error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	temp := s.path + ".tmp"
	file, err := os.Create(temp)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(s.items); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(temp, s.path)
}

func (s *Store) Upsert(name string, nextDue time.Time, now time.Time) (Checkin, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.items[name]
	if !ok {
		item = Checkin{Name: name, CreatedAt: now}
	}
	item.NextDue = nextDue
	item.LastSeen = now
	s.items[name] = item
	return item, s.Save()
}

func (s *Store) Get(name string) (Checkin, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.items[name]
	return item, ok
}

func main() {
	addr := envOr("ADDR", ":8080")
	storePath := envOr("STORE_PATH", "./data/checkins.json")

	store := NewStore(storePath)
	if err := store.Load(); err != nil {
		fatal(err)
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		writeText(w, http.StatusOK, "ok")
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			http.NotFound(w, r)
			return
		}
		if strings.Contains(name, "/") {
			http.Error(w, "invalid name", http.StatusBadRequest)
			return
		}
		switch r.Method {
		case http.MethodPost:
			handlePost(w, r, store, name)
		case http.MethodGet:
			handleGet(w, r, store, name)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	server := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	logf("listening on %s", addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fatal(err)
	}
}

func handlePost(w http.ResponseWriter, r *http.Request, store *Store, name string) {
	body, err := readBody(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	nextDue, err := parseNextDue(body, time.Now())
	if err != nil {
		http.Error(w, "invalid next due", http.StatusBadRequest)
		return
	}
	item, err := store.Upsert(name, nextDue, time.Now())
	if err != nil {
		http.Error(w, "failed to save", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func handleGet(w http.ResponseWriter, r *http.Request, store *Store, name string) {
	item, ok := store.Get(name)
	if !ok {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if time.Now().After(item.NextDue) {
		http.Error(w, "overdue", http.StatusGone)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func parseNextDue(input string, now time.Time) (time.Time, error) {
	if input == "" {
		return time.Time{}, errors.New("empty input")
	}
	if duration, err := time.ParseDuration(input); err == nil {
		if duration <= 0 {
			return time.Time{}, errors.New("duration must be positive")
		}
		return now.Add(duration), nil
	}
	if seconds, err := strconv.ParseInt(input, 10, 64); err == nil {
		if seconds <= 0 {
			return time.Time{}, errors.New("seconds must be positive")
		}
		return now.Add(time.Duration(seconds) * time.Second), nil
	}
	if ts, err := time.Parse(time.RFC3339, input); err == nil {
		return ts, nil
	}
	return time.Time{}, errors.New("unsupported format")
}

func readBody(r *http.Request) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r.Body, 1024))
	if err != nil {
		return "", err
	}
	if err := r.Body.Close(); err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(v)
}

func writeText(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, text)
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func logf(format string, args ...any) {
	fmt.Printf(format+"\n", args...)
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}
