package files

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"
)

// MaxEditSize is the largest file the editor will load or save.
const MaxEditSize = 2 << 20

// opSpec describes an operation: how many arguments it takes and how many of
// the leading ones are paths (which must be absolute).
var opSpecs = map[string]struct{ args, paths int }{
	"browse": {1, 1},
	"read":   {1, 1},
	"cat":    {1, 1},
	"write":  {1, 1},
	"create": {1, 1},
	"mkdir":  {1, 1},
	"delete": {1, 1},
	"rename": {2, 2},
	"copy":   {2, 2},
	"move":   {2, 2},
	"chmod":  {2, 1},
	"chown":  {3, 1},
	"upload": {2, 1},
}

// RunHelper executes one file operation and returns the process exit status.
// It runs in a child process that the server has already switched to the
// target account's identity, so every call is subject to normal Unix
// permission checks. Failures are written to stderr as "<kind>\t<message>".
func RunHelper(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	syscall.Umask(0o022)
	if err := runOp(args, stdin, stdout); err != nil {
		msg := strings.ReplaceAll(err.Error(), "\n", " ")
		fmt.Fprintf(stderr, "%s\t%s\n", kindOf(err), msg)
		return 1
	}
	return 0
}

func kindOf(err error) string {
	var fe *Error
	switch {
	case errors.As(err, &fe):
		return fe.Kind
	case errors.Is(err, fs.ErrPermission):
		return KindPermission
	case errors.Is(err, fs.ErrNotExist):
		return KindNotFound
	case errors.Is(err, fs.ErrExist):
		return KindExists
	}
	return KindOther
}

func runOp(args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) == 0 {
		return invalid("missing operation")
	}
	op, rest := args[0], args[1:]
	spec, ok := opSpecs[op]
	if !ok {
		return invalid("unknown operation %q", op)
	}
	if len(rest) != spec.args {
		return invalid("%s: wrong number of arguments", op)
	}
	for _, p := range rest[:spec.paths] {
		if !filepath.IsAbs(p) {
			return invalid("path must be absolute: %q", p)
		}
	}

	m := NewFileManager()
	switch op {
	case "browse":
		res, err := m.Browse(rest[0])
		if err != nil {
			return err
		}
		return json.NewEncoder(stdout).Encode(res)
	case "read":
		data, err := m.ReadText(rest[0], MaxEditSize)
		if err != nil {
			return err
		}
		_, err = stdout.Write(data)
		return err
	case "cat":
		f, err := m.Open(rest[0])
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(stdout, f)
		return err
	case "write":
		// Read everything first so a bad upload never truncates the file.
		data, err := io.ReadAll(io.LimitReader(stdin, MaxEditSize+1))
		if err != nil {
			return err
		}
		if len(data) > MaxEditSize {
			return invalid("content is too large (limit %d MiB)", MaxEditSize>>20)
		}
		return m.WriteFile(rest[0], data)
	case "create":
		return m.CreateFile(rest[0])
	case "mkdir":
		return m.CreateDir(rest[0])
	case "delete":
		if filepath.Clean(rest[0]) == "/" {
			return invalid("refusing to delete /")
		}
		return m.Delete(rest[0])
	case "rename":
		return m.Rename(rest[0], rest[1])
	case "copy":
		return m.Copy(rest[0], rest[1])
	case "move":
		return m.Move(rest[0], rest[1])
	case "chmod":
		return m.ChangeMode(rest[0], rest[1])
	case "chown":
		uid, err1 := strconv.Atoi(rest[1])
		gid, err2 := strconv.Atoi(rest[2])
		if err1 != nil || err2 != nil {
			return invalid("uid and gid must be numbers")
		}
		return m.ChangeOwner(rest[0], uid, gid)
	case "upload":
		return m.SaveUpload(rest[0], rest[1], stdin)
	}
	return nil
}

// Open opens a regular file for reading. Directories, FIFOs and devices are
// refused up front so a read can never block forever.
func (m *FileManager) Open(path string) (*os.File, error) {
	clean, err := m.resolvePath(path, false)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(clean)
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		return nil, invalid("%s is a directory", clean)
	}
	if !st.Mode().IsRegular() {
		return nil, invalid("%s is not a regular file", clean)
	}
	return os.Open(clean)
}

// ReadText reads a UTF-8 text file of at most limit bytes.
func (m *FileManager) ReadText(path string, limit int64) ([]byte, error) {
	f, err := m.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, invalid("file is too large to edit (limit %d MiB)", limit>>20)
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return nil, invalid("this is not a UTF-8 text file")
	}
	return data, nil
}
