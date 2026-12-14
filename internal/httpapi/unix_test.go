package httpapi

import (
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnixRelay(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "hub.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	upstream := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.RawQuery != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("browser request leaked into relay")
		}
		switch r.URL.Path {
		case "/v1/devices":
			io.WriteString(w, fixture)
		case "/v1/server/disks":
			io.WriteString(w, diskFixture)
		default:
			t.Error("unexpected upstream path")
			http.NotFound(w, r)
		}
	})}
	go upstream.Serve(listener)
	defer upstream.Close()
	handler, err := NewUnix(socket, http.NotFoundHandler(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	check := func(path string, code int, want string) {
		t.Helper()
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Cookie", "private")
		r.Header.Set("Authorization", "Bearer private")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != code || !strings.Contains(w.Body.String(), want) {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
	}
	check("/", 404, "")
	check("/v1/devices", 404, "")
	check("/api/devices?ignored=true", 200, `"co2_ppm":null`)
	check("/api/disks", 200, `"available_bytes":0`)
	upstream.Close()
	check("/api/devices", 503, "機器")
	check("/api/disks", 503, "空き容量")
	check("/healthz", 200, `"status":"ok"`)
}
