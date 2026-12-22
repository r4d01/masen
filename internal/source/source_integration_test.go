//go:build integration

package source

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func tlsReader(t *testing.T, h http.Handler, timeout time.Duration) (Reader, string) {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	return Reader{Transport: srv.Client().Transport, Timeout: timeout}, srv.URL
}

func TestReadURL(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ok.yaml.tmpl", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "body "+r.URL.RawQuery)
	})
	mux.HandleFunc("/404.yaml.tmpl", http.NotFound)
	mux.HandleFunc("/500.yaml.tmpl", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "x", 500)
	})
	mux.HandleFunc("/redir.yaml.tmpl", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/ok.yaml.tmpl", http.StatusFound)
	})
	mux.HandleFunc("/plain.yaml.tmpl", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/x", http.StatusFound)
	})
	mux.HandleFunc("/loop.yaml.tmpl", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop.yaml.tmpl", http.StatusFound)
	})
	mux.HandleFunc("/exact.yaml.tmpl", func(w http.ResponseWriter, r *http.Request) {
		w.Write(bytes.Repeat([]byte("a"), maxSize))
	})
	mux.HandleFunc("/big.yaml.tmpl", func(w http.ResponseWriter, r *http.Request) {
		w.Write(bytes.Repeat([]byte("a"), maxSize+1))
	})
	mux.HandleFunc("/stall.yaml.tmpl", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	})
	rd, base := tlsReader(t, mux, 500*time.Millisecond)

	tests := []struct {
		path    string
		want    string // exact body, if no error
		wantErr string // substring
		size    int
	}{
		{path: "/ok.yaml.tmpl", want: "body "},
		{path: "/ok.yaml.tmpl?raw=1", want: "body raw=1"},
		{path: "/redir.yaml.tmpl", want: "body "},
		{path: "/404.yaml.tmpl", wantErr: "HTTP 404 Not Found"},
		{path: "/500.yaml.tmpl", wantErr: "HTTP 500 Internal Server Error"},
		{path: "/plain.yaml.tmpl", wantErr: "redirect to http://example.com/x refused: --import fetches only https:// URLs"},
		{path: "/loop.yaml.tmpl", wantErr: "stopped after 10 redirects"},
		{path: "/exact.yaml.tmpl", size: maxSize},
		{path: "/big.yaml.tmpl", wantErr: "larger than 1 MiB"},
		{path: "/stall.yaml.tmpl", wantErr: "deadline"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got, err := rd.Read(base + tt.path)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want containing %q", err, tt.wantErr)
				}
				if strings.Contains(err.Error(), "Get \"") {
					t.Errorf("error still wrapped: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tt.size != 0 {
				if len(got) != tt.size {
					t.Fatalf("len = %d, want %d", len(got), tt.size)
				}
			} else if string(got) != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReadURLRedirectErrorsOmitSecrets(t *testing.T) {
	for _, tt := range []struct{ location, want string }{
		{"http://u:PASSWORD@example.com/x?token=SECRET#FRAG", "redirect to http://example.com/x refused: --import fetches only https:// URLs"},
		{"http:user:PASSWORD@h/x?token=SECRET", "redirect to <invalid URL> refused: --import fetches only https:// URLs"},
		{"http:foo?token=SECRET", "redirect to <invalid URL> refused: --import fetches only https:// URLs"},
		{"http://[::1?token=SECRET", "the server sent a redirect with an invalid URL"},
	} {
		rd, base := tlsReader(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", tt.location)
			w.WriteHeader(http.StatusFound)
		}), 0)
		_, err := rd.Read(base + "/a.yaml.tmpl")
		if err == nil || err.Error() != tt.want {
			t.Errorf("Location %q: err = %v, want %q", tt.location, err, tt.want)
		}
	}
}

func TestReadURLRefusesEleventhRedirect(t *testing.T) {
	n := 0
	rd, srvURL := tlsReader(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		if n > 11 {
			fmt.Fprint(w, "end")
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/r%d.yaml.tmpl", n), http.StatusFound)
	}), 0)
	if _, err := rd.Read(srvURL + "/start.yaml.tmpl"); err == nil || !strings.Contains(err.Error(), "stopped after 10 redirects") {
		t.Fatalf("err = %v", err)
	}
}

func TestReadFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.yaml.tmpl")
	if err := os.WriteFile(file, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "l.yaml.tmpl")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{file, link} {
		got, err := Reader{}.Read(p)
		if err != nil || string(got) != "hello" {
			t.Errorf("Read(%s) = %q, %v", p, got, err)
		}
	}

	big := filepath.Join(dir, "big.yaml.tmpl")
	os.WriteFile(big, bytes.Repeat([]byte("a"), maxSize+1), 0o600)
	if _, err := (Reader{}).Read(big); err == nil || err.Error() != "larger than 1 MiB" {
		t.Errorf("big file: %v", err)
	}

	directory := filepath.Join(dir, "d.yaml.tmpl")
	os.Mkdir(directory, 0o700)
	if _, err := (Reader{}).Read(directory); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Errorf("directory: %v", err)
	}

	if _, err := (Reader{}).Read(filepath.Join(dir, "missing.yaml.tmpl")); err == nil {
		t.Error("missing file accepted")
	}

	fifo := filepath.Join(dir, "f.yaml.tmpl")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := Reader{}.Read(fifo)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Errorf("fifo: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("reading a FIFO blocked")
	}
}

func TestReadChecksName(t *testing.T) {
	if _, err := (Reader{}).Read("http://h/x.yaml.tmpl"); err == nil {
		t.Error("http accepted")
	}
}

func TestZeroReaderUsesDefaultTransport(t *testing.T) {
	c := Reader{}.client()
	if c.Transport != http.DefaultTransport {
		t.Error("zero Reader does not use http.DefaultTransport")
	}
	if c.Timeout != 30*time.Second {
		t.Errorf("timeout = %v", c.Timeout)
	}
}
