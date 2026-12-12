package files

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// FileManager handles filesystem operations used by API handlers.
type FileManager struct {
	root       string
	pinnedPath string
	mu         sync.Mutex
	pinned     []string
}

// NewFileManager creates a file manager.
func NewFileManager(pinnedPath string) *FileManager {
	return &FileManager{root: "/", pinnedPath: pinnedPath, pinned: []string{}}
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

// Copy copies a file from src to dst.
func (m *FileManager) Copy(src, dst string) error {
	srcPath, err := m.resolvePath(src, false)
	if err != nil {
		return err
	}
	dstPath, err := m.resolvePath(dst, true)
	if err != nil {
		return err
	}

	sf, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer sf.Close()

	if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
		return err
	}

	df, err := os.Create(dstPath)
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

// LoadPinned loads pinned paths from disk.
func (m *FileManager) LoadPinned() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	data, err := os.ReadFile(m.pinnedPath)
	if err != nil {
		if os.IsNotExist(err) {
			m.pinned = []string{}
			return nil
		}
		return err
	}

	if len(data) == 0 {
		m.pinned = []string{}
		return nil
	}

	var paths []string
	if err := jsonUnmarshal(data, &paths); err != nil {
		return err
	}
	m.pinned = paths
	return nil
}

// SavePinned persists pinned paths to disk.
func (m *FileManager) SavePinned() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	data, err := jsonMarshalIndent(m.pinned)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(m.pinnedPath), 0755); err != nil {
		return err
	}
	return os.WriteFile(m.pinnedPath, data, 0644)
}

// GetPinned returns a copy of pinned paths.
func (m *FileManager) GetPinned() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.pinned))
	copy(out, m.pinned)
	return out
}

// AddPinned adds a path to the pinned set.
func (m *FileManager) AddPinned(path string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	clean := filepath.Clean(path)
	for _, p := range m.pinned {
		if p == clean {
			return
		}
	}
	m.pinned = append(m.pinned, clean)
	sort.Strings(m.pinned)
}

// RemovePinned removes a path from the pinned set.
func (m *FileManager) RemovePinned(path string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	clean := filepath.Clean(path)
	filtered := m.pinned[:0]
	for _, p := range m.pinned {
		if p != clean {
			filtered = append(filtered, p)
		}
	}
	m.pinned = append([]string{}, filtered...)
}

func jsonUnmarshal(data []byte, v interface{}) error {
	return json.Unmarshal(data, v)
}

func jsonMarshalIndent(v interface{}) ([]byte, error) {
	return json.MarshalIndent(v, "", "  ")
}
