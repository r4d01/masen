//go:build e2e

package e2e

import (
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

// collector is a host terminal that the test reads. The slave is the file to
// give to masen.
type collector struct {
	slave *os.File
	out   *procBuf
}

func newCollector(t *testing.T) *collector {
	t.Helper()
	master, slave := openPTY(t)
	c := &collector{slave: slave, out: &procBuf{}}
	go io.Copy(c.out, master) // ends with EIO or when the test closes the master
	t.Cleanup(func() { master.Close(); slave.Close() })
	return c
}

// waitFor waits until the terminal output has text.
func (c *collector) waitFor(t *testing.T, text string) {
	t.Helper()
	deadline := time.Now().Add(waitLimit)
	for !strings.Contains(c.out.String(), text) {
		if time.Now().After(deadline) {
			t.Fatalf("timeout while waiting for %q\nterminal output:\n%q", text, c.out.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// sameFile is a shell command that prints SAME if the descriptors a and b
// name the same terminal, and DIFFERENT if not.
func sameFile(a, b int) string {
	return fmt.Sprintf(`if [ "$(readlink /proc/$$/fd/%d)" = "$(readlink /proc/$$/fd/%d)" ]; then echo SAME; else echo DIFFERENT; fi`, a, b)
}

func TestStdoutAndStderrOnTwoTerminals(t *testing.T) {
	e := newEnv(t)
	outT, errT := newCollector(t), newCollector(t)
	script := `echo out-line; echo err-line >&2; echo end-out; echo end-err >&2; ` +
		"x=$(" + sameFile(1, 2) + `); echo $x >&2; echo end-check >&2`
	r := runOptsIn(t, e, runOpts{Stdout: outT.slave, Stderr: errT.slave}, "sh", "-c", script)
	if r.Code != 0 {
		t.Fatalf("exit code %d", r.Code)
	}
	outT.waitFor(t, "end-out\r\n")
	errT.waitFor(t, "end-check\r\n")
	if got := outT.out.String(); got != "out-line\r\nend-out\r\n" {
		t.Errorf("stdout terminal got %q", got)
	}
	// The warning and the summary of masen come first on stderr.
	if got := errT.out.String(); !strings.HasSuffix(got, "\r\nerr-line\r\nend-err\r\nDIFFERENT\r\nend-check\r\n") || strings.Contains(got, "out-line") {
		t.Errorf("stderr terminal got %q", got)
	}
}

func TestStdoutAndStderrOnOneTerminalKeepOrder(t *testing.T) {
	e := newEnv(t)
	c := newCollector(t)
	script := `for i in 1 2 3 4 5 6; do if [ $((i % 2)) = 0 ]; then echo line$i >&2; else echo line$i; fi; done; ` +
		sameFile(1, 2)
	runOptsIn(t, e, runOpts{Stdout: c.slave, Stderr: c.slave}, "sh", "-c", script)
	c.waitFor(t, "SAME\r\n")
	want := "line1\r\nline2\r\nline3\r\nline4\r\nline5\r\nline6\r\nSAME\r\n"
	if got := c.out.String(); !strings.HasSuffix(got, "\r\n"+want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDevTTYAndPTSShareOnePseudoTerminal(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	// Stdin and stderr are /dev/pts/N. The shell opens /dev/tty for stdout.
	script := "echo A; echo B >&2; " + sameFile(0, 1) + "; " + sameFile(1, 2) + "; echo END"
	s.send(masenBin + " sh -c '" + script + "' > /dev/tty\n")
	s.waitCount("END\r\n", 1)
	s.until("the output in order", func() bool {
		return strings.Contains(s.out.String(), "A\r\nB\r\nSAME\r\nSAME\r\nEND\r\n")
	})
	s.nextPrompt()
}

// A program on a stdin terminal and a stdout on another terminal: text for
// /dev/tty goes to the stdin terminal, and job control works.
func TestStdinAndStdoutOnTwoTerminals(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	before := s.ttyModes("BEFORE")
	outT := newCollector(t)
	outPath := outT.slave.Name()

	s.send(masenBin + ` sh -c 'echo TO-TTY > /dev/tty; echo TO-STDOUT; ` + sameFile(0, 1) +
		`; while read l; do echo "got-$l"; done' > ` + outPath + "\n")
	s.masenPID()
	s.waitCount("TO-TTY\r\n", 1)
	outT.waitFor(t, "DIFFERENT\r\n")
	if strings.Contains(s.out.String(), "TO-STDOUT\r\n") {
		t.Errorf("the stdin terminal got the stdout stream:\n%q", s.out.String())
	}
	if strings.Contains(outT.out.String(), "TO-TTY") {
		t.Errorf("the stdout terminal got the /dev/tty text:\n%q", outT.out.String())
	}
	converse(t, s.master, outT.out, "first")
	for round := 1; round <= 2; round++ {
		s.send(ctrlZ)
		s.nextPrompt()
		s.waitStopped("sh", true)
		if got := s.ttyModes("STOPPED"); got != before {
			t.Errorf("terminal modes after Ctrl-Z: %q, want %q", got, before)
		}
		s.send("fg\n")
		converse(t, s.master, outT.out, "again"+string(rune('0'+round)))
	}
	s.send(ctrlC)
	s.nextPrompt()
	if got := s.ttyModes("AFTER"); got != before {
		t.Errorf("terminal modes after Ctrl-C: %q, want %q", got, before)
	}
}
