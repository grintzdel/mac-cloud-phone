package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandlerAsksBrowsersToRevalidateThePage(t *testing.T) {
	for _, path := range []string{"/", "/dist/app.js"} {
		rec := httptest.NewRecorder()
		Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", path, rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
			t.Errorf("%s: Cache-Control %q", path, got)
		}
	}
}
