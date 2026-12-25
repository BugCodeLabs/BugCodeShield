package httputil

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestRequireValidIDs(t *testing.T) {
	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Use(RequireValidIDs)
		r.Get("/scans/{scanID}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	})
	for path, want := range map[string]int{
		"/scans/0b9f7f0e-7a55-4b0b-9a53-3a3f5b0a1c11": http.StatusOK,
		"/scans/1":           http.StatusNotFound,
		"/scans/not-a-uuid'": http.StatusNotFound,
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != want {
			t.Errorf("%s: got %d, want %d", path, w.Code, want)
		}
	}
}
