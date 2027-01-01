package files

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func writeFixture(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func TestCopyFilePreservesContentAndMode(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.txt")
	dst := filepath.Join(dir, "sub", "dst.txt")
	writeFixture(t, src, "hello copy", 0o600)

	m := NewFileManager()
	if err := m.Copy(src, dst); err != nil {
		t.Fatalf("Copy: %v", err)
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello copy" {
		t.Errorf("copied content = %q", data)
	}
	st, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("copied mode = %o, want 600", st.Mode().Perm())
	}
	// The source must be untouched.
	if _, err := os.Stat(src); err != nil {
		t.Errorf("source missing after copy: %v", err)
	}
}

func TestCopyDirRecursiveWithSymlink(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "tree")
	writeFixture(t, filepath.Join(src, "a.txt"), "a", 0o644)
	writeFixture(t, filepath.Join(src, "nested", "b.txt"), "b", 0o644)
	if err := os.Symlink("a.txt", filepath.Join(src, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	dst := filepath.Join(dir, "copy-of-tree")

	m := NewFileManager()
	if err := m.Copy(src, dst); err != nil {
		t.Fatalf("Copy: %v", err)
	}
	for _, p := range []string{"a.txt", filepath.Join("nested", "b.txt")} {
		if _, err := os.Stat(filepath.Join(dst, p)); err != nil {
			t.Errorf("expected copied entry %s: %v", p, err)
		}
	}
	st, err := os.Lstat(filepath.Join(dst, "link"))
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode()&os.ModeSymlink == 0 {
		t.Error("symlink must be copied as a symlink, not followed")
	}
}

func TestMoveWithinFilesystem(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "old.txt")
	dst := filepath.Join(dir, "sub", "new.txt")
	writeFixture(t, src, "move me", 0o644)

	m := NewFileManager()
	if err := m.Move(src, dst); err != nil {
		t.Fatalf("Move: %v", err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Error("source must be gone after move")
	}
	data, err := os.ReadFile(dst)
	if err != nil || string(data) != "move me" {
		t.Errorf("destination content = %q, err = %v", data, err)
	}
}

func TestMoveRefusals(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "dir")
	writeFixture(t, filepath.Join(src, "f.txt"), "x", 0o644)

	m := NewFileManager()
	if err := m.Move(src, src); err == nil {
		t.Error("moving onto itself must fail")
	}
	if err := m.Move(src, filepath.Join(src, "inner")); err == nil {
		t.Error("moving a directory into itself must fail")
	}
	// The source tree must still be intact.
	if _, err := os.Stat(filepath.Join(src, "f.txt")); err != nil {
		t.Errorf("source damaged by refused move: %v", err)
	}
}

// TestMoveCrossDevice verifies the copy+delete fallback when /dev/shm is a
// different filesystem (typical on Linux: tmpfs vs disk).
func TestMoveCrossDevice(t *testing.T) {
	srcDir := t.TempDir() // usually on disk
	if _, err := os.Stat("/dev/shm"); err != nil {
		t.Skip("no /dev/shm")
	}
	var srcStat, shmStat syscall.Stat_t
	if err := syscall.Stat(srcDir, &srcStat); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Stat("/dev/shm", &shmStat); err != nil {
		t.Skip("cannot stat /dev/shm")
	}
	if srcStat.Dev == shmStat.Dev {
		t.Skip("/dev/shm is on the same filesystem")
	}

	dstDir, err := os.MkdirTemp("/dev/shm", "hsui-test-")
	if err != nil {
		t.Skipf("cannot create dir in /dev/shm: %v", err)
	}
	defer os.RemoveAll(dstDir)

	src := filepath.Join(srcDir, "xfer.txt")
	dst := filepath.Join(dstDir, "xfer.txt")
	writeFixture(t, src, "cross device", 0o644)

	m := NewFileManager()
	if err := m.Move(src, dst); err != nil {
		t.Fatalf("cross-device Move: %v", err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Error("source must be removed after cross-device move")
	}
	data, err := os.ReadFile(dst)
	if err != nil || string(data) != "cross device" {
		t.Errorf("destination content = %q, err = %v", data, err)
	}
}

func TestMoveOpSpec(t *testing.T) {
	spec, ok := opSpecs["move"]
	if !ok {
		t.Fatal("move operation is not registered in opSpecs")
	}
	if spec.args != 2 || spec.paths != 2 {
		t.Errorf("move spec = %+v, want 2 args, 2 paths", spec)
	}
}
