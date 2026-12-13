package menu

import "golang.org/x/sys/unix"

// wakePipe is a self-pipe: Wake makes Fd readable, which ends a poll. The
// zero value and a nil pointer are "not open".
type wakePipe struct {
	r, w int
	open bool
}

func newWakePipe() (*wakePipe, error) {
	var p [2]int
	if err := unix.Pipe2(p[:], unix.O_CLOEXEC); err != nil {
		return nil, err
	}
	return &wakePipe{r: p[0], w: p[1], open: true}, nil
}

// Fd is the read end, to poll for POLLIN.
func (p *wakePipe) Fd() int { return p.r }

// Wake makes the read end readable. It is safe to call several times.
func (p *wakePipe) Wake() { _, _ = unix.Write(p.w, []byte{1}) }

// Close closes both ends. A second call does nothing.
func (p *wakePipe) Close() {
	if p == nil || !p.open {
		return
	}
	p.open = false
	_ = unix.Close(p.r)
	_ = unix.Close(p.w)
}
