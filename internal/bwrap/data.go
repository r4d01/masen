package bwrap

import (
	"io"
	"os"
)

// emptyPipe returns the read end of a pipe that is already at end of file.
func emptyPipe() (*os.File, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	w.Close()
	return r, nil
}

// generatedConfig returns the read end of a pipe that delivers the generated
// ssh_config: the masen block, then the host's file. A goroutine feeds the
// pipe, because the content may exceed the pipe buffer. If the reader closes
// early, the goroutine stops.
func generatedConfig(hostFile string) (*os.File, error) {
	src, err := os.Open(hostFile)
	if err != nil {
		return nil, err
	}
	r, w, err := os.Pipe()
	if err != nil {
		src.Close()
		return nil, err
	}
	go func() {
		defer src.Close()
		defer w.Close()
		if _, err := io.WriteString(w, sshConfigHead); err != nil {
			return
		}
		io.Copy(w, src)
	}()
	return r, nil
}
