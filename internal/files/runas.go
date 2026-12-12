package files

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"strconv"
	"strings"
	"syscall"
)

// HelperArg is the first command-line argument that makes the binary run a
// single file operation instead of the web server (see RunHelper).
const HelperArg = "__fs-helper"

// Error kinds reported by the helper process.
const (
	KindPermission = "permission"
	KindNotFound   = "notfound"
	KindExists     = "exists"
	KindInvalid    = "invalid"
	KindOther      = "other"
)

// Error is a file operation failure with a coarse category the HTTP layer maps
// to a status code.
type Error struct {
	Kind    string
	Message string
}

func (e *Error) Error() string { return e.Message }

func invalid(format string, args ...interface{}) *Error {
	return &Error{Kind: KindInvalid, Message: fmt.Sprintf(format, args...)}
}

// Actor is the Linux account that file operations are performed as.
type Actor struct {
	Username string
	UID      uint32
	GID      uint32
	Groups   []uint32
}

// NewActor looks up an account and its group memberships.
func NewActor(username string) (*Actor, error) {
	u, err := user.Lookup(username)
	if err != nil {
		return nil, err
	}
	uid, err := strconv.ParseUint(u.Uid, 10, 32)
	if err != nil {
		return nil, err
	}
	gid, err := strconv.ParseUint(u.Gid, 10, 32)
	if err != nil {
		return nil, err
	}

	a := &Actor{Username: u.Username, UID: uint32(uid), GID: uint32(gid), Groups: []uint32{uint32(gid)}}
	if ids, err := u.GroupIds(); err == nil {
		for _, id := range ids {
			if g, err := strconv.ParseUint(id, 10, 32); err == nil && uint32(g) != a.GID {
				a.Groups = append(a.Groups, uint32(g))
			}
		}
	}
	return a, nil
}

// Exec runs one file operation in a child process that has dropped to the
// actor's UID, GID and supplementary groups before it starts. The kernel, not
// this program, therefore decides what the account may read or change.
func (a *Actor) Exec(ctx context.Context, stdin io.Reader, stdout io.Writer, op string, args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return &Error{Kind: KindOther, Message: err.Error()}
	}

	cmd := exec.CommandContext(ctx, exe, append([]string{HelperArg, op}, args...)...)
	cmd.Dir = "/"
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C"}
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	switch {
	case os.Geteuid() == 0:
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{
			Uid: a.UID, Gid: a.GID, Groups: a.Groups,
		}}
	case int(a.UID) != os.Geteuid():
		return &Error{Kind: KindPermission, Message: "the server is not running as root, so it cannot act as " + a.Username}
	}

	err = cmd.Run()
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return &Error{Kind: KindOther, Message: "the operation was cancelled or timed out"}
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		kind, msg, found := strings.Cut(strings.TrimSpace(stderr.String()), "\t")
		if !found {
			return &Error{Kind: KindOther, Message: "file helper failed: " + strings.TrimSpace(stderr.String())}
		}
		return &Error{Kind: kind, Message: msg}
	}
	return &Error{Kind: KindOther, Message: err.Error()}
}

// Run executes an operation whose output is not needed.
func (a *Actor) Run(ctx context.Context, op string, args ...string) error {
	return a.Exec(ctx, nil, nil, op, args...)
}

// Output executes an operation and returns what it printed.
func (a *Actor) Output(ctx context.Context, op string, args ...string) ([]byte, error) {
	var out bytes.Buffer
	if err := a.Exec(ctx, nil, &out, op, args...); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
