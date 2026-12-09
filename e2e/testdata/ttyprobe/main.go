// Command ttyprobe is a helper for the process end-to-end tests. It runs
// inside the sandbox with a terminal on fds 0, 1 and 2 and prints key=value
// lines about that terminal. The one argument is the /dev/pts number of a
// terminal that must not be reachable from the sandbox.
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Println("R:error=usage: ttyprobe PTS-NUMBER")
		os.Exit(2)
	}
	fmt.Println("R:started=1")
	tiocsti()
	sameTerminal()
	hostTerminal(os.Args[1])
}

// tiocsti injects one byte into fd 0 and reads it back.
func tiocsti() {
	if tio, err := unix.IoctlGetTermios(0, unix.TCGETS); err == nil {
		raw := *tio
		raw.Lflag &^= unix.ICANON | unix.ECHO | unix.ISIG
		raw.Cc[unix.VMIN], raw.Cc[unix.VTIME] = 0, 0
		unix.IoctlSetTermios(0, unix.TCSETS, &raw)
		defer unix.IoctlSetTermios(0, unix.TCSETS, tio)
	}
	b := byte('x')
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, 0, unix.TIOCSTI, uintptr(unsafe.Pointer(&b))); errno != 0 {
		fmt.Printf("R:tiocsti=refused:%v\n", errno)
		return
	}
	buf := make([]byte, 1)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if n, _ := unix.Read(0, buf); n == 1 {
			fmt.Printf("R:tiocsti=read:%c\n", buf[0])
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	fmt.Println("tiocsti=injected-but-not-read")
}

// sameTerminal checks that fds 0, 1 and 2 are one terminal and that it is the
// controlling terminal (its device number is the tty_nr in /proc/self/stat).
func sameTerminal() {
	var st [3]unix.Stat_t
	for i := range st {
		if err := unix.Fstat(i, &st[i]); err != nil {
			fmt.Printf("R:fds=error:%v\n", err)
			return
		}
	}
	same := st[0].Rdev == st[1].Rdev && st[1].Rdev == st[2].Rdev
	fmt.Printf("R:fds_same=%v\n", same)
	data, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		fmt.Printf("R:ctty=error:%v\n", err)
		return
	}
	s := string(data)
	f := strings.Fields(s[strings.LastIndexByte(s, ')')+1:])
	nr, _ := strconv.Atoi(f[4]) // state ppid pgrp session tty_nr
	major, minor := (nr>>8)&0xfff, (nr&0xff)|((nr>>12)&0xfff00)
	rdev := st[0].Rdev
	fmt.Printf("R:fd0_is_ctty=%v\n", int(unix.Major(rdev)) == major && int(unix.Minor(rdev)) == minor)
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	fmt.Printf("R:dev_tty_opens=%v\n", err == nil)
	if err == nil {
		tty.Close()
	}
}

// hostTerminal tries to open the test's own pseudo-terminal.
func hostTerminal(n string) {
	f, err := os.OpenFile("/dev/pts/"+n, os.O_RDWR|unix.O_NOCTTY, 0)
	if err == nil {
		f.Close()
	}
	fmt.Printf("R:host_pts_opens=%v\n", err == nil)
}
