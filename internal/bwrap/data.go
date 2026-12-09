package bwrap

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"strings"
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
// ssh_config: the masen block, then the host's file with its Include lines
// dropped (see dropIncludes). A goroutine feeds the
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
		dropIncludes(w, src)
	}()
	return r, nil
}

// dropIncludes copies r to w line by line, replacing every Include directive
// with "# masen: dropped: <original line>". OpenSSH refuses root-owned files
// reached through Include, because root appears as nobody in the sandbox. Other
// lines pass through byte for byte. There is no line-length limit.
func dropIncludes(w io.Writer, r io.Reader) error {
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 {
			if isInclude(line) {
				if _, werr := io.WriteString(w, "# masen: dropped: "); werr != nil {
					return werr
				}
			}
			if _, werr := w.Write(line); werr != nil {
				return werr
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// isInclude reports whether the line's first word is "include", compared
// case-insensitively, ending at whitespace, "=" or the end of the line.
func isInclude(line []byte) bool {
	line = bytes.TrimLeft(line, " \t")
	const word = "include"
	if len(line) < len(word) || !strings.EqualFold(string(line[:len(word)]), word) {
		return false
	}
	if len(line) == len(word) {
		return true
	}
	switch line[len(word)] {
	case ' ', '\t', '=', '\r', '\n':
		return true
	}
	return false
}
