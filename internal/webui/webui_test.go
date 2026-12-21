package webui

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestHandler(t *testing.T) {
	h := handler(fstest.MapFS{
		"index.html":      {Data: []byte("<html>index</html>")},
		"assets/app-1.js": {Data: []byte("js")},
		"favicon.svg":     {Data: []byte("<svg/>")},
	})
	tests := []struct {
		path, want string
		code       int
		cache      string
	}{
		{"/", "<html>index</html>", 200, "no-cache"},
		{"/history", "<html>index</html>", 200, "no-cache"},
		{"/groups/2", "<html>index</html>", 200, "no-cache"},
		{"/assets/app-1.js", "js", 200, "public, max-age=31536000, immutable"},
		{"/favicon.svg", "<svg/>", 200, ""},
		{"/assets/missing.js", "404 page not found\n", 404, ""},
		// Traversal is cleaned away; an extension-less path is a client route.
		{"/../../etc/passwd", "<html>index</html>", 200, "no-cache"},
		{"/../../etc/hosts.txt", "404 page not found\n", 404, ""},
	}
	for _, tt := range tests {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", tt.path, nil))
		if w.Code != tt.code || w.Body.String() != tt.want || w.Header().Get("Cache-Control") != tt.cache {
			t.Errorf("%s: %d %q cache %q", tt.path, w.Code, w.Body.String(), w.Header().Get("Cache-Control"))
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", w.Code)
	}
}

func TestHandlerWithoutBuild(t *testing.T) {
	w := httptest.NewRecorder()
	handler(fstest.MapFS{}).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", w.Code)
	}
}
