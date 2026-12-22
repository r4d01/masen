// Package source reads the template that --import names: a local file or an
// https:// URL. It reads the template once, on the host. It knows nothing about
// project files, YAML or variables.
package source

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// maxSize is the size limit of a project file. A bigger template could never be
// saved.
const maxSize = 1 << 20

const (
	defaultTimeout = 30 * time.Second
	maxRedirects   = 10
	suffix         = ".yaml.tmpl"
)

// Check validates the name of an import source without any I/O. A source that
// contains "://" must be an https URL with a host. Any other source is a local
// path, used as given. The name must end in .yaml.tmpl.
func Check(src string) error {
	name := filepath.Base(src)
	if strings.Contains(src, "://") {
		u, err := url.Parse(src)
		if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" {
			return fmt.Errorf("--import takes a local file or an https:// URL, not %s", Display(src))
		}
		name = u.Path
	}
	if !strings.HasSuffix(name, suffix) {
		return fmt.Errorf("%s is not a project file template: --import takes a .yaml.tmpl file", Display(src))
	}
	return nil
}

// Display returns src in a form that is safe to print. For a URL it omits the
// user information, the query and the fragment, which can hold a password or a
// token. A malformed URL, or one without "//" after the scheme, gives
// "<invalid URL>". A source without "://" is a
// local path and stays as it is.
func Display(src string) string {
	if !strings.Contains(src, "://") {
		return src
	}
	u, err := url.Parse(src)
	if err != nil {
		return "<invalid URL>"
	}
	return displayURL(u)
}

// displayURL prints u without the user information, the query and the fragment.
// An opaque URL such as "http:user:pw@h/x" has no separate parts to omit, so it
// gives "<invalid URL>".
func displayURL(u *url.URL) string {
	if u.Opaque != "" {
		return "<invalid URL>"
	}
	safe := *u
	safe.User = nil
	safe.RawQuery = ""
	safe.ForceQuery = false
	safe.Fragment = ""
	safe.RawFragment = ""
	return safe.String()
}

// badRedirectPrefix starts the error of net/http for a Location header that is
// not a URL. That error holds the raw header value, so fetch replaces it.
const badRedirectPrefix = "failed to parse Location header"

// Reader reads import sources. The zero Reader is the production setting.
type Reader struct {
	// Transport is used for URLs. nil means http.DefaultTransport.
	Transport http.RoundTripper
	// Timeout covers a whole fetch. Zero means 30 seconds.
	Timeout time.Duration
}

// Read returns the bytes of the file or URL src, at most 1 MiB.
func (r Reader) Read(src string) ([]byte, error) {
	if err := Check(src); err != nil {
		return nil, err
	}
	if strings.Contains(src, "://") {
		return r.fetch(src)
	}
	return readFile(src)
}

func readFile(path string) ([]byte, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	return readLimited(f)
}

func (r Reader) client() *http.Client {
	transport := r.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	timeout := r.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}
	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" {
				return fmt.Errorf("redirect to %s refused: --import fetches only https:// URLs", displayURL(req.URL))
			}
			if len(via) >= maxRedirects {
				return fmt.Errorf("stopped after %d redirects", maxRedirects)
			}
			return nil
		},
	}
}

func (r Reader) fetch(src string) ([]byte, error) {
	resp, err := r.client().Get(src)
	if err != nil {
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		if strings.HasPrefix(err.Error(), badRedirectPrefix) {
			err = errors.New("the server sent a redirect with an invalid URL")
		}
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %s", resp.Status)
	}
	return readLimited(resp.Body)
}

func readLimited(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxSize+1))
	if err != nil {
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return nil, err
	}
	if len(data) > maxSize {
		return nil, errors.New("larger than 1 MiB")
	}
	return data, nil
}
