package router

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/donseba/go-router/middleware"
)

func TestRecover(t *testing.T) {
	t.Run("Recover from panic", func(t *testing.T) {
		mux := http.NewServeMux()
		r := New(mux, "Example API", "1.0.0")

		r.Use(middleware.Recover)

		r.Get("/panic", func(w http.ResponseWriter, r *http.Request) {
			panic("Panic!")
		})

		ts := httptest.NewServer(r)
		defer ts.Close()

		res, err := http.Get(ts.URL + "/panic")
		if err != nil {
			t.Error(err)
		}

		if res.StatusCode != http.StatusInternalServerError {
			t.Errorf("Expected status code %d, got %d", http.StatusInternalServerError, res.StatusCode)
		}

	})
}

func TestTimer(t *testing.T) {
	t.Run("Timer middleware", func(t *testing.T) {
		mux := http.NewServeMux()
		r := New(mux, "Example API", "1.0.0")

		r.Use(middleware.Timer)

		r.Get("/timer", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		ts := httptest.NewServer(r)
		defer ts.Close()

		res, err := http.Get(ts.URL + "/timer")
		if err != nil {
			t.Error(err)
		}

		if res.StatusCode != http.StatusOK {
			t.Errorf("Expected status code %d, got %d", http.StatusOK, res.StatusCode)
		}
	})
}

// The example of the README: a limit for every route, and a higher one for
// uploads.
func TestBodyLimitPerRoute(t *testing.T) {
	r := New(http.NewServeMux(), "test", "1.0.0")
	r.Use(middleware.BodyLimit(10))

	read := func(w http.ResponseWriter, req *http.Request) {
		if _, err := io.ReadAll(req.Body); err != nil {
			http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		}
	}

	r.Post("/form", read)
	r.Post("/upload", read).Use(middleware.BodyLimit(1000))
	r.Group("/import", func(imports *Router) {
		imports.Use(middleware.BodyLimit(100))
		imports.Post("/file", read)
	})

	for path, limit := range map[string]int{"/form": 10, "/upload": 1000, "/import/file": 100} {
		for size, want := range map[int]int{limit: http.StatusOK, limit + 1: http.StatusRequestEntityTooLarge} {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, strings.NewReader(strings.Repeat("a", size))))

			if w.Code != want {
				t.Errorf("%s with %d bytes: %d, want %d", path, size, w.Code, want)
			}
		}
	}
}
