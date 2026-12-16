//go:build !linux

package terminal

import (
	"fmt"
	"os"
	"syscall"
)

// openPTY is unavailable outside Linux; HomeServerUI only targets Linux.
func openPTY(cols, rows uint16) (master, slave *os.File, err error) {
	return nil, nil, fmt.Errorf("terminal sessions are only supported on Linux")
}

func setWindowSize(fd int, cols, rows uint16) error {
	return fmt.Errorf("terminal sessions are only supported on Linux")
}

func processAttr(acct Account, cttyFD int) *syscall.SysProcAttr {
	return nil
}
