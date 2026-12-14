package forward

import (
	"errors"
	"fmt"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/r4d01/masen/internal/spec"
)

func TestListenError(t *testing.T) {
	mk := func(entry string) spec.Port {
		p, err := spec.ParsePort(entry)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	wrap := func(e error) error { return fmt.Errorf("listen tcp: %w", e) }
	tests := []struct {
		entry string
		err   error
		want  string
	}{
		{"3000", wrap(unix.EADDRINUSE), `port "3000": cannot open 127.0.0.1:3000 on the host: address already in use; stop the program using it or choose another host port with HOSTPORT:3000`},
		{"192.168.1.50:8080:3000", wrap(unix.EADDRNOTAVAIL), `port "192.168.1.50:8080:3000": cannot open 192.168.1.50:8080 on the host: cannot assign requested address; use an address this host has, or 0.0.0.0`},
		{"80:8080", wrap(unix.EACCES), `port "80:8080": cannot open 127.0.0.1:80 on the host: permission denied; choose a host port from 1024 up, for example 8080:8080`},
		{"3000", errors.New("boom"), `port "3000": cannot open 127.0.0.1:3000 on the host: boom`},
	}
	for _, tt := range tests {
		if got := listenError(mk(tt.entry), tt.err).Error(); got != tt.want {
			t.Errorf("got  %s\nwant %s", got, tt.want)
		}
	}
}
