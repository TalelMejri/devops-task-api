package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// do sends a request to the handler and returns the recorded response.
func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHealth(t *testing.T) {
	rec := do(t, newRouter(NewStore()), http.MethodGet, "/health", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok"`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestSecurityHeaders(t *testing.T) {
	rec := do(t, securityHeaders(newRouter(NewStore())), http.MethodGet, "/tasks/404", "")
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" {
		t.Fatalf("missing security headers: %v", rec.Header())
	}
}

func TestTaskLifecycle(t *testing.T) {
	h := newRouter(NewStore())

	rec := do(t, h, http.MethodPost, "/tasks", `{"title":"  learn docker  "}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: got %d %s", rec.Code, rec.Body)
	}
	var created Task
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID != 1 || created.Title != "learn docker" {
		t.Fatalf("unexpected task %+v (title must be trimmed)", created)
	}
	do(t, h, http.MethodPost, "/tasks", `{"title":"learn k8s"}`)

	rec = do(t, h, http.MethodGet, "/tasks", "")
	var tasks []Task
	_ = json.Unmarshal(rec.Body.Bytes(), &tasks)
	if len(tasks) != 2 || tasks[0].ID != 1 || tasks[1].ID != 2 {
		t.Fatalf("list: want 2 tasks sorted by id, got %+v", tasks)
	}

	if rec = do(t, h, http.MethodGet, "/tasks/1", ""); rec.Code != http.StatusOK {
		t.Fatalf("get: got %d", rec.Code)
	}
	if rec = do(t, h, http.MethodDelete, "/tasks/1", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: got %d", rec.Code)
	}
	if rec = do(t, h, http.MethodGet, "/tasks/1", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("get after delete: got %d", rec.Code)
	}
}

func TestErrors(t *testing.T) {
	h := newRouter(NewStore())
	cases := []struct {
		name, method, path, body string
		want                     int
	}{
		{"invalid json", http.MethodPost, "/tasks", `{bad`, http.StatusBadRequest},
		{"empty title", http.MethodPost, "/tasks", `{"title":"   "}`, http.StatusBadRequest},
		{"title too long", http.MethodPost, "/tasks", `{"title":"` + strings.Repeat("a", 201) + `"}`, http.StatusBadRequest},
		{"non-numeric id", http.MethodGet, "/tasks/abc", "", http.StatusBadRequest},
		{"negative id", http.MethodGet, "/tasks/-1", "", http.StatusBadRequest},
		{"missing task", http.MethodDelete, "/tasks/42", "", http.StatusNotFound},
		{"wrong method", http.MethodPatch, "/tasks", "", http.StatusMethodNotAllowed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if rec := do(t, h, c.method, c.path, c.body); rec.Code != c.want {
				t.Fatalf("got %d, want %d (%s)", rec.Code, c.want, rec.Body)
			}
		})
	}
}

func TestMetricsAreRecorded(t *testing.T) {
	h := instrument(newRouter(NewStore()))
	do(t, h, http.MethodGet, "/tasks/7", "") // 404 on a templated route
	rec := do(t, h, http.MethodGet, "/metrics", "")
	body := rec.Body.String()
	for _, want := range []string{
		`http_requests_total{method="GET",route="GET /tasks/{id}",status="404"} 1`,
		`http_request_duration_seconds_bucket{method="GET",route="GET /tasks/{id}"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics output is missing %q", want)
		}
	}
}
