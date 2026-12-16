//go:build linux

package terminal

import (
	"fmt"
	"os"
	"strconv"
	"syscall"
	"unsafe"
)

// winsize mirrors struct winsize from <termios.h>.
type winsize struct {
	Rows, Cols, Xpixel, Ypixel uint16
}

// openPTY allocates a pseudo-terminal pair and sets its window size.
func openPTY(cols, rows uint16) (master, slave *os.File, err error) {
	m, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("open /dev/ptmx: %w", err)
	}
	defer func() {
		if err != nil {
			m.Close()
		}
	}()

	n, err := ioctl(m.Fd(), syscall.TIOCGPTN)
	if err != nil {
		return nil, nil, fmt.Errorf("get pty number: %w", err)
	}
	// Clear the lock flag so the slave side can be opened.
	var zero uint32
	if err := ioctlSet(m.Fd(), syscall.TIOCSPTLCK, zero); err != nil {
		return nil, nil, fmt.Errorf("unlock pty: %w", err)
	}

	s, err := os.OpenFile("/dev/pts/"+strconv.Itoa(int(n)), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("open pty slave: %w", err)
	}

	if err := setWindowSize(int(m.Fd()), cols, rows); err != nil {
		s.Close()
		return nil, nil, err
	}
	return m, s, nil
}

// setWindowSize sets the PTY window size so the shell sees the right COLUMNS/LINES.
func setWindowSize(fd int, cols, rows uint16) error {
	ws := winsize{Rows: rows, Cols: cols}
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.TIOCSWINSZ, uintptr(unsafe.Pointer(&ws))); errno != 0 {
		return fmt.Errorf("set window size: %w", errno)
	}
	return nil
}

func ioctl(fd, req uintptr) (uint32, error) {
	var n uint32
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(unsafe.Pointer(&n))); errno != 0 {
		return 0, errno
	}
	return n, nil
}

func ioctlSet(fd, req uintptr, value uint32) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(unsafe.Pointer(&value))); errno != 0 {
		return errno
	}
	return nil
}

// processAttr builds the SysProcAttr that starts the shell as the account,
// in its own session with the PTY slave as controlling terminal.
func processAttr(acct Account, cttyFD int) *syscall.SysProcAttr {
	attr := &syscall.SysProcAttr{
		Setsid: true,
		Setctty: true,
		Ctty:   cttyFD,
	}
	// Dropping privileges only works as root; when unprivileged (tests,
	// non-root servers) the child keeps our own UID, which is what we want.
	if os.Geteuid() == 0 {
		attr.Credential = &syscall.Credential{
			Uid:    acct.UID,
			Gid:    acct.GID,
			Groups: acct.Groups,
		}
	}
	return attr
}
