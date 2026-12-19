// Command task-api is a small in-memory REST API for managing tasks.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel/trace"
)

// Task is the resource exposed by the API.
type Task struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

// Store keeps tasks in memory; the mutex makes it safe for concurrent requests.
type Store struct {
	mu     sync.Mutex
	tasks  map[int]Task
	nextID int
}

func NewStore() *Store { return &Store{tasks: map[int]Task{}, nextID: 1} }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError logs the client error as a structured WARN line and returns a JSON error body.
func writeError(w http.ResponseWriter, r *http.Request, status int, msg string) {
	slog.WarnContext(r.Context(), "request error", "method", r.Method, "path", r.URL.Path, "status", status, "error", msg,
		"trace_id", trace.SpanContextFromContext(r.Context()).TraceID().String())
	writeJSON(w, status, map[string]string{"error": msg})
}

// list returns all tasks sorted by ID (Go maps have no order).
func (s *Store) list(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	out := make([]Task, 0, len(s.tasks))
	for _, t := range s.tasks {
		out = append(out, t)
	}
	s.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	writeJSON(w, http.StatusOK, out)
}

// create validates the JSON body and stores a new task.
func (s *Store) create(w http.ResponseWriter, r *http.Request) {
	var t Task
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // reject bodies larger than 1 MiB
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if t.Title = strings.TrimSpace(t.Title); t.Title == "" || len(t.Title) > 200 {
		writeError(w, r, http.StatusBadRequest, "title is required (1-200 characters)")
		return
	}
	s.mu.Lock()
	t.ID = s.nextID
	s.nextID++
	s.tasks[t.ID] = t
	s.mu.Unlock()
	writeJSON(w, http.StatusCreated, t)
}

// item handles GET and DELETE on /tasks/{id}.
func (s *Store) item(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		writeError(w, r, http.StatusBadRequest, "id must be a positive integer")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t, found := s.tasks[id]
	switch {
	case !found:
		writeError(w, r, http.StatusNotFound, "task not found")
	case r.Method == http.MethodDelete:
		delete(s.tasks, id)
		w.WriteHeader(http.StatusNoContent)
	default:
		writeJSON(w, http.StatusOK, t)
	}
}

// newRouter maps "METHOD /path" patterns (Go 1.22+ routing) to handlers.
func newRouter(s *Store) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /tasks", s.list)
	mux.HandleFunc("POST /tasks", s.create)
	mux.HandleFunc("GET /tasks/{id}", s.item)
	mux.HandleFunc("DELETE /tasks/{id}", s.item)
	mux.Handle("GET /metrics", promhttp.Handler())
	return mux
}

// securityHeaders adds the headers requested by the OWASP ZAP (DAST) scan to every response.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil))) // structured JSON logs
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	defer setupTracing(ctx)()
	port := cmp.Or(os.Getenv("PORT"), "8080")
	srv := &http.Server{Addr: ":" + port, Handler: securityHeaders(instrument(newRouter(NewStore()))), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		slog.Info("starting server", "port", port)
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server failed", "error", err)
			stop()
		}
	}()
	<-ctx.Done() // wait for Ctrl+C or Kubernetes' SIGTERM, then finish in-flight requests
	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
