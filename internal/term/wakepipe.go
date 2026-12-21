package term

import "golang.org/x/sys/unix"

// wakePipe lets one goroutine wake another goroutine that polls its read end.
// The zero value and a nil pointer are a pipe that is not open: Close does
// nothing.
type wakePipe struct {
	r, w int
	open bool
}

func newWakePipe() (*wakePipe, error) {
	var p [2]int
	if err := unix.Pipe2(p[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
		return nil, err
	}
	return &wakePipe{r: p[0], w: p[1], open: true}, nil
}

// Fd returns the read end. It becomes readable after Wake is called.
func (p *wakePipe) Fd() int { return p.r }

// Wake makes the read end readable. If the pipe is full, it is already
// readable, so Wake ignores the write error (EAGAIN).
func (p *wakePipe) Wake() {
	_, _ = unix.Write(p.w, []byte{0})
}

// Close closes both ends. It is safe to call more than once.
func (p *wakePipe) Close() {
	if p == nil || !p.open {
		return
	}
	p.open = false
	_ = unix.Close(p.r)
	_ = unix.Close(p.w)
}
