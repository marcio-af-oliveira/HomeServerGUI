package files

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// allowedRoot is the absolute root path that file operations are confined to.
var allowedRoot = "/"

// validatePath ensures the given path is within the allowed root and contains no traversal.
func validatePath(path string) (string, error) {
	if path == "" {
		path = "/"
	}

	cleaned := filepath.Clean(path)
	if !filepath.IsAbs(cleaned) {
		cleaned = filepath.Join("/", cleaned)
	}

	resolved, err := filepath.EvalSymlinks(cleaned)
	if err != nil {
		resolved = cleaned
	}

	rel, err := filepath.Rel(allowedRoot, resolved)
	if err != nil {
		return "", fmt.Errorf("path is outside allowed root: %s", path)
	}
	if strings.HasPrefix(rel, "..") || rel == ".." {
		return "", fmt.Errorf("path traversal detected: %s", path)
	}

	return resolved, nil
}

// FileInfo represents file or directory metadata.
type FileInfo struct {
	Name        string    `json:"name"`
	Path        string    `json:"path"`
	Size        int64     `json:"size"`
	Mode        string    `json:"mode"`
	ModeNumeric string    `json:"mode_numeric"`
	IsDir       bool      `json:"is_dir"`
	ModTime     time.Time `json:"mod_time"`
	Owner       string    `json:"owner"`
	Group       string    `json:"group"`
	MimeType    string    `json:"mime_type"`
}

// BrowseResponse represents a directory listing response.
type BrowseResponse struct {
	Path   string     `json:"path"`
	Parent string     `json:"parent"`
	Items  []FileInfo `json:"items"`
	Total  int        `json:"total"`
}

// FileManager handles filesystem operations.
type FileManager struct {
	rootPath string
	pinned   []string
	config   string
}

// NewFileManager creates a new file manager.
func NewFileManager(configPath string) *FileManager {
	return &FileManager{
		rootPath: "/",
		config:   configPath,
		pinned:   []string{"/home", "/etc", "/var/log", "/mnt", "/opt"},
	}
}

// Browse lists the contents of a directory.
func (fm *FileManager) Browse(path string) (*BrowseResponse, error) {
	cleanPath, err := validatePath(path)
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(cleanPath)
	if err != nil {
		return nil, err
	}

	var items []FileInfo
	for _, entry := range entries {
		fullPath := filepath.Join(cleanPath, entry.Name())

		_, err := validatePath(fullPath)
		if err != nil {
			continue
		}

		info, err := entry.Info()
		if err != nil {
			continue
		}

		modeNumeric := fmt.Sprintf("%o", info.Mode().Perm())
		item := FileInfo{
			Name:        entry.Name(),
			Path:        fullPath,
			Size:        info.Size(),
			Mode:        info.Mode().String(),
			ModeNumeric: modeNumeric,
			IsDir:       info.IsDir(),
			ModTime:     info.ModTime(),
		}

		if !info.IsDir() {
			item.MimeType = mime.TypeByExtension(filepath.Ext(entry.Name()))
		}

		items = append(items, item)
	}

	sortFileInfos(items)

	parent := "/"
	if cleanPath != "/" {
		parent = filepath.Dir(cleanPath)
	}

	return &BrowseResponse{
		Path:   cleanPath,
		Parent: parent,
		Items:  items,
		Total:  len(items),
	}, nil
}

// ReadFile reads the contents of a file.
func (fm *FileManager) ReadFile(path string) ([]byte, error) {
	cleanPath, err := validatePath(path)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(cleanPath)
}

// WriteFile writes content to a file.
func (fm *FileManager) WriteFile(path string, content []byte) error {
	cleanPath, err := validatePath(path)
	if err != nil {
		return err
	}
	return os.WriteFile(cleanPath, content, 0644)
}

// CreateFile creates a new empty file.
func (fm *FileManager) CreateFile(path string) error {
	cleanPath, err := validatePath(path)
	if err != nil {
		return err
	}
	f, err := os.Create(cleanPath)
	if err != nil {
		return err
	}
	return f.Close()
}

// CreateDir creates a new directory.
func (fm *FileManager) CreateDir(path string) error {
	cleanPath, err := validatePath(path)
	if err != nil {
		return err
	}
	return os.MkdirAll(cleanPath, 0755)
}

// Delete removes a file or directory.
func (fm *FileManager) Delete(path string) error {
	cleanPath, err := validatePath(path)
	if err != nil {
		return err
	}
	return os.RemoveAll(cleanPath)
}

// Rename moves or renames a file/directory.
func (fm *FileManager) Rename(oldPath, newPath string) error {
	cleanOld, err := validatePath(oldPath)
	if err != nil {
		return err
	}
	cleanNew, err := validatePath(newPath)
	if err != nil {
		return err
	}
	return os.Rename(cleanOld, cleanNew)
}

// Copy copies a file.
func (fm *FileManager) Copy(src, dst string) error {
	cleanSrc, err := validatePath(src)
	if err != nil {
		return err
	}
	cleanDst, err := validatePath(dst)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(cleanSrc)
	if err != nil {
		return err
	}
	return os.WriteFile(cleanDst, data, 0644)
}

// ChangeMode changes file permissions (chmod).
func (fm *FileManager) ChangeMode(path string, mode string) error {
	cleanPath, err := validatePath(path)
	if err != nil {
		return err
	}
	perm, err := strconv.ParseInt(mode, 8, 32)
	if err != nil {
		return err
	}
	return os.Chmod(cleanPath, os.FileMode(perm))
}

// ChangeOwner changes file owner/group (chown).
func (fm *FileManager) ChangeOwner(path string, uid, gid int) error {
	cleanPath, err := validatePath(path)
	if err != nil {
		return err
	}
	return os.Chown(cleanPath, uid, gid)
}

// UploadFile handles multipart file upload.
func (fm *FileManager) UploadFile(file multipart.File, header *multipart.FileHeader, destDir string) error {
	cleanDest, err := validatePath(destDir)
	if err != nil {
		return err
	}

	safeName := filepath.Base(header.Filename)
	dstPath := filepath.Join(cleanDest, safeName)

	_, err = validatePath(dstPath)
	if err != nil {
		return err
	}

	out, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, file)
	return err
}

// DownloadFile reads a file for download.
func (fm *FileManager) DownloadFile(path string) ([]byte, string, error) {
	cleanPath, err := validatePath(path)
	if err != nil {
		return nil, "", err
	}
	data, err := os.ReadFile(cleanPath)
	if err != nil {
		return nil, "", err
	}
	contentType := mime.TypeByExtension(filepath.Ext(path))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	return data, contentType, nil
}

// IsMediaFile checks if a file is a supported media type.
func IsMediaFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	for _, e := range append([]string{".jpg", ".jpeg", ".png", ".webp", ".gif", ".svg"}, []string{".mp4", ".webm", ".mkv", ".avi"}...) {
		if ext == e {
			return true
		}
	}
	return false
}

// IsImage checks if a file is an image.
func IsImage(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	imageExts := []string{".jpg", ".jpeg", ".png", ".webp", ".gif", ".svg"}
	for _, e := range imageExts {
		if ext == e {
			return true
		}
	}
	return false
}

// DownloadFile reads a file for download with streaming and proper headers.
func (fm *FileManager) DownloadFile(path string) (int64, string, http.ServeContentHandler) {
	cleanPath, err := validatePath(path)
	if err != nil {
		return 0, "", nil
	}

	info, err := os.Stat(cleanPath)
	if err != nil {
		return 0, "", nil
	}

	size := info.Size()
	ext := strings.ToLower(filepath.Ext(cleanPath))
	contentType := mime.TypeByExtension(ext)
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	// Return a ServeContent handler that supports Range requests and streaming
	return size, contentType, func(r *http.Request) (int64, io.ReadCloser, error) {
		f, err := os.Open(cleanPath)
		if err != nil {
			return 0, nil, err
		}
		defer f.Close()

		// Handle Range requests
		if rangeStart := r.Header.Get("Range"); rangeStart != "" {
			if strings.HasPrefix(rangeStart, "bytes=") {
				var start, end int64
				_, err := fmt.Sscanf(rangeStart[6:], "%d-%d", &start, &end)
				if err != nil {
					f.Close()
					return 0, nil, nil
				}
				if start < 0 || start >= size {
					f.Close()
					return 0, nil, nil
				}
				if end < 0 {
					end = size - 1
				}
				if end >= size {
					end = size - 1
				}
				if start > end {
					f.Close()
					return 0, nil, nil
				}

				// Seek to start and read the range
				f.Seek(start, 0)
				remaining := end - start + 1
				return size, io.NopCloser(io.LimitReader(f, remaining)), nil
			}
		}

		// Full file download with streaming
		return size, io.NopCloser(f), nil
	}
}

// UploadFile handles multipart file upload with streaming and security.
func (fm *FileManager) UploadFile(r *http.Request, destDir string, maxSize int64, overwrite bool) ([]uploadResult, error) {
	if err := r.ParseMultipartForm(maxSize); err != nil {
		return nil, fmt.Errorf("failed to parse multipart form: %w", err)
	}

	cleanDest, err := validatePath(destDir)
	if err != nil {
		return nil, fmt.Errorf("invalid destination directory: %w", err)
	}

	var results []uploadResult

	for _, files := range r.MultipartForm.File {
		for _, fheader := range files {
			result := uploadResult{Filename: filepath.Base(fheader.Filename), Success: false}

			// Sanitize filename: reject path traversal, slashes, control characters
			safeName := sanitizeFilename(fheader.Filename)
			if safeName == "" {
				result.Error = "invalid filename"
				results = append(results, result)
				continue
			}

			dstPath := filepath.Join(cleanDest, safeName)

			// Check if file already exists and overwrite is not allowed
			if _, err := os.Stat(dstPath); err == nil && !overwrite {
				result.Error = "file already exists (use overwrite flag)"
				results = append(results, result)
				continue
			}

			// Open destination file for writing (create new or truncate)
			f, err := os.Create(dstPath)
			if err != nil {
				result.Error = fmt.Sprintf("failed to create destination file: %v", err)
				results = append(results, result)
				continue
			}

			// Stream uploaded parts to disk
			src, err := fheader.Open()
			if err != nil {
				f.Close()
				result.Error = fmt.Sprintf("failed to read uploaded file: %v", err)
				results = append(results, result)
				continue
			}
			defer src.Close()

			// Copy with size limit and progress
			written, err := io.CopyN(f, src, maxSize)
			if err != nil && err != io.EOF {
				f.Close()
				result.Error = fmt.Sprintf("failed to write uploaded file: %v", err)
				results = append(results, result)
				continue
			}

			// Apply permissions if running as root
			if fm != nil && fm.rootPath != "" {
				os.Chmod(dstPath, 0644)
				// Try to set ownership if available
				if u, _ := user.Lookup("root"); u != nil {
					gid, _ := strconv.Atoi(u.PrimaryGroup)
					os.Chown(dstPath, 0, gid)
				}
			}

			f.Close()
			result.Success = true
			result.Written = written
			result.FinalPath = dstPath
			results = append(results, result)
		}
	}

	return results, nil
}

// sanitizeFilename removes path traversal sequences and invalid characters from filenames.
func sanitizeFilename(name string) string {
	// Remove directory components
	name = filepath.Base(name)

	// Replace invalid characters (control characters, slashes, etc.)
	var safe strings.Builder
	for _, ch := range name {
		if ch == '/' || ch == '\\' || ch == ':' || ch == '|' || ch == '*' || ch == '?' || ch == '"' || ch == '<' || ch == '>' || ch == '\0' {
			safe.WriteRune('_')
		} else if ch < 0x20 || ch == 0x7F { // control characters
			// skip
		} else {
			safe.WriteRune(ch)
		}
	}

	result := safe.String()
	// Ensure result is not empty and not just underscores
	if result == "" || result == "_" {
		return ""
	}
	return result
}

// uploadResult represents the result of a single file upload.
type uploadResult struct {
	Filename       string `json:"filename"`
	FinalPath      string `json:"final_path"`
	Written        int64  `json:"written"`
	Success        bool   `json:"success"`
	Error          string `json:"error"`
}

// FileInfoResponse represents file info for API responses.
type FileInfoResponse struct {
	Name        string    `json:"name"`
	Path        string    `json:"path"`
	Size        int64     `json:"size"`
	Mode        string    `json:"mode"`
	ModeNumeric string    `json:"mode_numeric"`
	IsDir       bool      `json:"is_dir"`
	MimeType    string    `json:"mime_type"`
}

// GetPinned returns pinned directories.
func (fm *FileManager) GetPinned() []string {
	return fm.pinned
}

// AddPinned adds a directory to pinned list.
func (fm *FileManager) AddPinned(path string) {
	cleanPath, err := validatePath(path)
	if err != nil {
		return
	}
	for _, p := range fm.pinned {
		if p == cleanPath {
			return
		}
	}
	fm.pinned = append(fm.pinned, cleanPath)
}

// RemovePinned removes a directory from pinned list.
func (fm *FileManager) RemovePinned(path string) {
	cleanPath, err := validatePath(path)
	if err != nil {
		return
	}
	for i, p := range fm.pinned {
		if p == cleanPath {
			fm.pinned = append(fm.pinned[:i], fm.pinned[i+1:]...)
			break
		}
	}
}

// SavePinned persists pinned directories to config file.
func (fm *FileManager) SavePinned() error {
	data, err := json.Marshal(fm.pinned)
	if err != nil {
		return err
	}
	return os.WriteFile(fm.config, data, 0644)
}

// LoadPinned loads pinned directories from config file.
func (fm *FileManager) LoadPinned() error {
	data, err := os.ReadFile(fm.config)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, &fm.pinned)
}

// sortFileInfos sorts directories first, then alphabetically.
func sortFileInfos(items []FileInfo) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].IsDir != items[j].IsDir {
			return items[i].IsDir
		}
		return items[i].Name < items[j].Name
	})
}