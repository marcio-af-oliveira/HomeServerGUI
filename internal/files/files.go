package files

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// FileManager handles filesystem operations. It is used inside the helper
// process that runs as the signed-in user.
type FileManager struct {
	root string
}

// NewFileManager creates a file manager rooted at "/".
func NewFileManager() *FileManager {
	return &FileManager{root: "/"}
}

// Browse lists entries for a directory path.
func (m *FileManager) Browse(path string) (map[string]interface{}, error) {
	clean, err := m.resolvePath(path, false)
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(clean)
	if err != nil {
		return nil, err
	}

	items := make([]map[string]interface{}, 0, len(entries))
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}
		isDir := entry.IsDir()
		if entry.Type()&os.ModeSymlink != 0 {
			// Show a link to a directory as a directory so it can be opened.
			if target, err := os.Stat(filepath.Join(clean, entry.Name())); err == nil {
				isDir = target.IsDir()
			}
		}
		items = append(items, map[string]interface{}{
			"name":     entry.Name(),
			"path":     filepath.Join(clean, entry.Name()),
			"is_dir":   isDir,
			"size":     info.Size(),
			"mode":     info.Mode().String(),
			"modified": info.ModTime().UTC(),
		})
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i]["name"].(string) < items[j]["name"].(string)
	})

	return map[string]interface{}{
		"path":  clean,
		"items": items,
	}, nil
}

// WriteFile writes bytes to a file.
func (m *FileManager) WriteFile(path string, data []byte) error {
	clean, err := m.resolvePath(path, true)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(clean), 0755); err != nil {
		return err
	}
	return os.WriteFile(clean, data, 0644)
}

// CreateFile creates an empty file if missing.
func (m *FileManager) CreateFile(path string) error {
	clean, err := m.resolvePath(path, true)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(clean), 0755); err != nil {
		return err
	}
	f, err := os.OpenFile(clean, os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	return f.Close()
}

// CreateDir creates a directory tree.
func (m *FileManager) CreateDir(path string) error {
	clean, err := m.resolvePath(path, true)
	if err != nil {
		return err
	}
	return os.MkdirAll(clean, 0755)
}

// Delete removes a file or directory recursively. A symbolic link is removed
// itself, never the thing it points to.
func (m *FileManager) Delete(path string) error {
	clean, err := m.resolvePath(path, true)
	if err != nil {
		return err
	}
	return os.RemoveAll(clean)
}

// Rename renames a file or directory (a symbolic link is renamed itself).
func (m *FileManager) Rename(oldPath, newPath string) error {
	src, err := m.resolvePath(oldPath, true)
	if err != nil {
		return err
	}
	dst, err := m.resolvePath(newPath, true)
	if err != nil {
		return err
	}
	return os.Rename(src, dst)
}

// Copy copies a file or directory tree from src to dst. Symbolic links are
// copied as links, never followed; file modes are preserved.
func (m *FileManager) Copy(src, dst string) error {
	srcPath, err := m.resolvePath(src, false)
	if err != nil {
		return err
	}
	dstPath, err := m.resolvePath(dst, true)
	if err != nil {
		return err
	}
	return copyPath(srcPath, dstPath)
}

// Move moves a file or directory from src to dst. It first tries an atomic
// rename; when src and dst live on different filesystems it falls back to a
// recursive copy followed by a delete of the source.
func (m *FileManager) Move(src, dst string) error {
	srcPath, err := m.resolvePath(src, true)
	if err != nil {
		return err
	}
	dstPath, err := m.resolvePath(dst, true)
	if err != nil {
		return err
	}

	srcClean := filepath.Clean(srcPath)
	dstClean := filepath.Clean(dstPath)
	if srcClean == dstClean {
		return invalid("source and destination are the same")
	}
	// Moving a directory into itself would recurse forever.
	if strings.HasPrefix(dstClean, srcClean+string(filepath.Separator)) {
		return invalid("cannot move a directory into itself")
	}

	if err := os.Rename(srcClean, dstClean); err == nil {
		return nil
	}
	// Cross-device rename fails with EXDEV; copy then delete covers it.
	if err := copyPath(srcClean, dstClean); err != nil {
		return err
	}
	return os.RemoveAll(srcClean)
}

// copyPath recursively copies one filesystem entry.
func copyPath(src, dst string) error {
	st, err := os.Lstat(src)
	if err != nil {
		return err
	}

	switch {
	case st.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return err
		}
		return os.Symlink(target, dst)
	case st.IsDir():
		if err := os.MkdirAll(dst, st.Mode().Perm()); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := copyPath(filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name())); err != nil {
				return err
			}
		}
		return nil
	default:
		if !st.Mode().IsRegular() {
			return invalid("%s is not a regular file or directory", src)
		}
		return copyFile(src, dst, st.Mode().Perm())
	}
}

// copyFile copies one regular file, preserving its permission bits.
func copyFile(src, dst string, mode os.FileMode) error {
	sf, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sf.Close()

	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	df, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	defer df.Close()

	_, err = io.Copy(df, sf)
	return err
}

// ChangeMode updates file permissions from an octal mode string.
func (m *FileManager) ChangeMode(path, mode string) error {
	v, err := strconv.ParseUint(mode, 8, 32)
	if err != nil {
		return err
	}
	clean, err := m.resolvePath(path, false)
	if err != nil {
		return err
	}
	return os.Chmod(clean, os.FileMode(v))
}

// ChangeOwner changes file owner/group.
func (m *FileManager) ChangeOwner(path string, uid, gid int) error {
	clean, err := m.resolvePath(path, false)
	if err != nil {
		return err
	}
	return os.Chown(clean, uid, gid)
}

// SaveUpload stores uploaded content as a file named name inside destDir.
func (m *FileManager) SaveUpload(destDir, name string, r io.Reader) error {
	baseDir, err := m.resolvePath(destDir, false)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(baseDir, 0755); err != nil {
		return err
	}

	name = filepath.Base(name)
	if name == "." || name == "" || strings.ContainsRune(name, os.PathSeparator) || strings.Contains(name, "..") {
		return fmt.Errorf("invalid upload filename")
	}
	target := filepath.Join(baseDir, name)
	out, err := os.Create(target)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, r)
	return err
}

func (m *FileManager) resolvePath(path string, allowNotExist bool) (string, error) {
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) {
		clean = filepath.Join(m.root, clean)
	}

	rootClean := filepath.Clean(m.root)
	if rootClean == "" {
		rootClean = "/"
	}

	target := clean
	if allowNotExist {
		parent := filepath.Dir(clean)
		resolvedParent, err := filepath.EvalSymlinks(parent)
		if err != nil {
			if os.IsNotExist(err) {
				resolvedParent = parent
			} else {
				return "", err
			}
		}
		target = filepath.Join(resolvedParent, filepath.Base(clean))
	} else {
		resolved, err := filepath.EvalSymlinks(clean)
		if err != nil {
			return "", err
		}
		target = resolved
	}

	target = filepath.Clean(target)
	// With root "/" the prefix must stay "/", not "//", or every path is rejected.
	rootPrefix := rootClean
	if !strings.HasSuffix(rootPrefix, string(os.PathSeparator)) {
		rootPrefix += string(os.PathSeparator)
	}
	if target != rootClean && !strings.HasPrefix(target, rootPrefix) {
		return "", fmt.Errorf("path escapes allowed root")
	}

	return target, nil
}

