package files

import (
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
)

// FileManager handles filesystem operations used by API handlers.
type FileManager struct {
	pinnedPath string
	mu         sync.Mutex
	pinned     []string
}

// NewFileManager creates a file manager.
func NewFileManager(pinnedPath string) *FileManager {
	return &FileManager{pinnedPath: pinnedPath, pinned: []string{}}
}

// Browse lists entries for a directory path.
func (m *FileManager) Browse(path string) (map[string]interface{}, error) {
	clean := filepath.Clean(path)
	if clean == "." {
		clean = "/"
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
		items = append(items, map[string]interface{}{
			"name":     entry.Name(),
			"path":     filepath.Join(clean, entry.Name()),
			"is_dir":   entry.IsDir(),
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

// ReadFile reads a file from disk.
func (m *FileManager) ReadFile(path string) ([]byte, error) {
	return os.ReadFile(filepath.Clean(path))
}

// WriteFile writes bytes to a file.
func (m *FileManager) WriteFile(path string, data []byte) error {
	clean := filepath.Clean(path)
	if err := os.MkdirAll(filepath.Dir(clean), 0755); err != nil {
		return err
	}
	return os.WriteFile(clean, data, 0644)
}

// CreateFile creates an empty file if missing.
func (m *FileManager) CreateFile(path string) error {
	clean := filepath.Clean(path)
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
	return os.MkdirAll(filepath.Clean(path), 0755)
}

// Delete removes a file or directory recursively.
func (m *FileManager) Delete(path string) error {
	return os.RemoveAll(filepath.Clean(path))
}

// Rename renames a file or directory.
func (m *FileManager) Rename(oldPath, newPath string) error {
	return os.Rename(filepath.Clean(oldPath), filepath.Clean(newPath))
}

// Copy copies a file from src to dst.
func (m *FileManager) Copy(src, dst string) error {
	sf, err := os.Open(filepath.Clean(src))
	if err != nil {
		return err
	}
	defer sf.Close()

	if err := os.MkdirAll(filepath.Dir(filepath.Clean(dst)), 0755); err != nil {
		return err
	}

	df, err := os.Create(filepath.Clean(dst))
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
	return os.Chmod(filepath.Clean(path), os.FileMode(v))
}

// ChangeOwner changes file owner/group.
func (m *FileManager) ChangeOwner(path string, uid, gid int) error {
	return os.Chown(filepath.Clean(path), uid, gid)
}

// UploadFile stores an uploaded multipart file in destDir.
func (m *FileManager) UploadFile(file multipart.File, header *multipart.FileHeader, destDir string) error {
	if err := os.MkdirAll(filepath.Clean(destDir), 0755); err != nil {
		return err
	}
	target := filepath.Join(filepath.Clean(destDir), filepath.Base(header.Filename))
	out, err := os.Create(target)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, file)
	return err
}

// DownloadFile returns file bytes and a detected content type.
func (m *FileManager) DownloadFile(path string) ([]byte, string, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, "", err
	}
	contentType := http.DetectContentType(data)
	return data, contentType, nil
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
