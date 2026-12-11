package server

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"io/ioutil"
	"log"
	"mime"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/marcio-af-oliveira/HomeServerGUI/internal/auth"
	"github.com/marcio-af-oliveira/HomeServerGUI/internal/config"
	"github.com/marcio-af-oliveira/HomeServerGUI/internal/disks"
	"github.com/marcio-af-oliveira/HomeServerGUI/internal/docker"
	"github.com/marcio-af-oliveira/HomeServerGUI/internal/files"
	"github.com/marcio-af-oliveira/HomeServerGUI/internal/metrics"
	"github.com/marcio-af-oliveira/HomeServerGUI/internal/packages"
	"github.com/marcio-af-oliveira/HomeServerGUI/internal/users"
)

//go:embed all:webdist
var embeddedWebDist embed.FS

var frontendFS fs.FS

func init() {
	sub, err := fs.Sub(embeddedWebDist, "webdist")
	if err != nil {
		frontendFS = embeddedWebDist
		return
	}
	frontendFS = sub
}

// Server represents the HTTP server.
type Server struct {
	cfg              *config.Config
	authVerifier     *auth.Verifier
	sessionMgr       *auth.SessionManager
	metricsCollector *metrics.Collector
	pkgManager       *packages.Manager
	fileManager      *files.FileManager
	diskManager      *disks.Manager
	userManager      *users.Manager
	dockerManager    *docker.Manager
	wsClients        map[http.ResponseWriter]bool
	httpServer       *http.Server
	loginMu          sync.Mutex
	failedLogins     map[string]int
	blockedUntil     map[string]time.Time
}

// New creates a new server instance.
func New(cfg *config.Config) (*Server, error) {
	s := &Server{
		cfg:             cfg,
		authVerifier:    auth.NewVerifier(),
		sessionMgr:      auth.NewSessionManager(time.Duration(cfg.Auth.SessionTimeout) * time.Second),
		metricsCollector: metrics.NewCollector(),
		pkgManager:      packages.NewManager(),
		fileManager:     files.NewFileManager("/etc/homeserver-ui/pinned.json"),
		diskManager:     disks.NewManager(),
		userManager:     users.NewManager(),
		dockerManager:   docker.NewManager(cfg.Docker.Host, cfg.Docker.Enabled),
		wsClients:       make(map[http.ResponseWriter]bool),
		failedLogins:    make(map[string]int),
		blockedUntil:    make(map[string]time.Time),
	}

	s.fileManager.LoadPinned()
	return s, nil
}

// Start starts the HTTP server.
func (s *Server) Start(addr string) error {
	mux := http.NewServeMux()

	// authed: any logged-in Linux user. admin: root or sudo/wheel/admin members.
	authed := s.requireAuth
	admin := func(h http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireAdmin(h)) }

	// Auth routes (public)
	mux.HandleFunc("/api/auth/login", s.handleLogin)
	mux.HandleFunc("/api/auth/logout", s.handleLogout)
	mux.HandleFunc("/api/auth/me", s.handleMe)

	// Metrics routes
	mux.HandleFunc("/api/metrics", authed(s.handleMetrics))
	mux.HandleFunc("/api/metrics/stream", authed(s.handleMetricsStream))

	// Package routes
	mux.HandleFunc("/api/packages", admin(s.handlePackages))
	mux.HandleFunc("/api/packages/update", admin(s.handlePackagesUpdate))
	mux.HandleFunc("/api/packages/upgrade", admin(s.handlePackagesUpgrade))
	mux.HandleFunc("/api/packages/search", admin(s.handlePackagesSearch))
	mux.HandleFunc("/api/packages/updates", admin(s.handlePackagesUpdates))

	// File routes: reading is available to every user (non-admins are confined
	// to their home directory); anything that modifies files is admin-only.
	mux.HandleFunc("/api/files/browse", authed(s.handleFilesBrowse))
	mux.HandleFunc("/api/files/read", authed(s.handleFilesRead))
	mux.HandleFunc("/api/files/write", admin(s.handleFilesWrite))
	mux.HandleFunc("/api/files/create", admin(s.handleFilesCreate))
	mux.HandleFunc("/api/files/mkdir", admin(s.handleFilesMkdir))
	mux.HandleFunc("/api/files/delete", admin(s.handleFilesDelete))
	mux.HandleFunc("/api/files/rename", admin(s.handleFilesRename))
	mux.HandleFunc("/api/files/copy", admin(s.handleFilesCopy))
	mux.HandleFunc("/api/files/chmod", admin(s.handleFilesChmod))
	mux.HandleFunc("/api/files/chown", admin(s.handleFilesChown))
	mux.HandleFunc("/api/files/upload", admin(s.handleFilesUpload))
	mux.HandleFunc("/api/files/download", authed(s.handleFilesDownload))
	mux.HandleFunc("/api/files/pinned", authed(s.handleFilesPinned))
	mux.HandleFunc("/api/files/pinned/add", admin(s.handleFilesPinnedAdd))
	mux.HandleFunc("/api/files/pinned/remove", admin(s.handleFilesPinnedRemove))

	// Disk routes
	mux.HandleFunc("/api/disks", authed(s.handleDisksList))
	mux.HandleFunc("/api/disks/usage", authed(s.handleDisksUsage))
	mux.HandleFunc("/api/disks/mount", admin(s.handleDisksMount))
	mux.HandleFunc("/api/disks/unmount", admin(s.handleDisksUnmount))
	mux.HandleFunc("/api/disks/fstab", admin(s.handleDisksFstab))

	// User routes
	mux.HandleFunc("/api/users", admin(s.handleUsers))
	mux.HandleFunc("/api/users/groups", admin(s.handleUserGroups))

	// Docker routes
	mux.HandleFunc("/api/docker/info", admin(s.handleDockerInfo))
	mux.HandleFunc("/api/docker/containers", admin(s.handleDockerContainers))
	mux.HandleFunc("/api/docker/containers/start", admin(s.handleDockerStart))
	mux.HandleFunc("/api/docker/containers/stop", admin(s.handleDockerStop))
	mux.HandleFunc("/api/docker/containers/restart", admin(s.handleDockerRestart))
	mux.HandleFunc("/api/docker/containers/logs", admin(s.handleDockerLogs))

	// Settings routes
	mux.HandleFunc("/api/settings", admin(s.handleSettings))

	// WebSocket
	mux.HandleFunc("/ws", authed(s.handleWebSocket))

	// Serve frontend (SPA fallback)
	mux.Handle("/", http.HandlerFunc(s.serveFrontend))

	handler := s.corsMiddleware(s.loggingMiddleware(mux))

	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Duration(s.cfg.Server.ReadTimeout) * time.Second,
		WriteTimeout:      time.Duration(s.cfg.Server.WriteTimeout) * time.Second,
		IdleTimeout:       time.Duration(s.cfg.Server.IdleTimeout) * time.Second,
	}
	s.httpServer = srv

	return srv.ListenAndServe()
}

type sessionCtxKey struct{}

// sessionFrom returns the authenticated session attached by requireAuth.
func sessionFrom(r *http.Request) *auth.Session {
	sess, _ := r.Context().Value(sessionCtxKey{}).(*auth.Session)
	return sess
}

// requireAuth middleware checks for a valid session and attaches it to the request context.
func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := s.getSessionToken(r)
		if token == "" {
			writeError(w, http.StatusUnauthorized, "Not authenticated")
			return
		}
		session := s.sessionMgr.Get(token)
		if session == nil {
			writeError(w, http.StatusUnauthorized, "Session expired")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), sessionCtxKey{}, session)))
	}
}

// requireAdmin must be chained after requireAuth. It only lets administrators
// (root or sudo/wheel/admin members) through.
func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess := sessionFrom(r)
		if sess == nil || !sess.IsSudoer {
			writeError(w, http.StatusForbidden, "Administrator privileges required")
			return
		}
		next(w, r)
	}
}

// filesFor returns the file manager for the session user: unrestricted for
// administrators, confined to the home directory for everyone else.
func (s *Server) filesFor(r *http.Request) (*files.FileManager, error) {
	sess := sessionFrom(r)
	if sess == nil {
		return nil, fmt.Errorf("no session")
	}
	if sess.IsSudoer {
		return s.fileManager, nil
	}
	return s.fileManager.Scoped(sess.Home)
}

func (s *Server) getSessionToken(r *http.Request) string {
	cookie, err := r.Cookie("session")
	if err != nil {
		return ""
	}
	return cookie.Value
}

// corsMiddleware adds CORS headers.
func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Cookie")
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// loggingMiddleware logs requests.
func (s *Server) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s %v", r.Method, r.URL.Path, r.RemoteAddr, time.Since(start))
	})
}

// serveFrontend serves embedded frontend files with SPA fallback.
func (s *Server) serveFrontend(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	// Don't interfere with API routes
	if strings.HasPrefix(path, "/api/") {
		http.NotFound(w, r)
		return
	}
	if path == "/" {
		path = "/index.html"
	}

	// Strip leading slash
	cleanPath := strings.TrimPrefix(path, "/")
	if strings.Contains(cleanPath, "..") {
		http.NotFound(w, r)
		return
	}

	// Try to serve the file
	data, err := fs.ReadFile(frontendFS, cleanPath)
	if err != nil {
		if strings.Contains(cleanPath, ".") {
			http.NotFound(w, r)
			return
		}

		data, err = fs.ReadFile(frontendFS, "index.html")
		if err != nil {
			http.Error(w, "frontend assets are not available", http.StatusServiceUnavailable)
			return
		}
		cleanPath = "index.html"
	}

	contentType := mime.TypeByExtension(filepath.Ext(cleanPath))
	if contentType == "" {
		if cleanPath == "index.html" {
			contentType = "text/html; charset=utf-8"
		} else {
			contentType = "application/octet-stream"
		}
	}

	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

// writeJSON sends a JSON response.
func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

// writeError sends a JSON error response.
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// LoginRequest represents a login request.
type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// handleLogin authenticates a user and creates a session.
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if !s.allowLoginAttempt(r) {
		writeError(w, http.StatusTooManyRequests, "Too many failed login attempts")
		return
	}

	var req LoginRequest
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if err := s.authVerifier.Authenticate(req.Username, req.Password); err != nil {
		log.Printf("auth: failed login for %q from %s: %v", req.Username, s.clientIP(r), err)
		s.recordFailedLogin(r)
		time.Sleep(400 * time.Millisecond)
		writeError(w, http.StatusUnauthorized, "Invalid username or password")
		return
	}
	s.clearFailedLogin(r)

	identity, err := s.authVerifier.Identity(req.Username)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "Invalid username or password")
		return
	}

	session := s.sessionMgr.Create(identity)
	if session == nil {
		writeError(w, http.StatusInternalServerError, "Failed to create session")
		return
	}
	log.Printf("auth: %s logged in (admin=%v) from %s", identity.Username, identity.Admin, s.clientIP(r))

	secureCookie := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")

	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    session.Token(),
		Path:     "/",
		HttpOnly: true,
		Secure:   secureCookie,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   s.cfg.Auth.SessionTimeout,
	})

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success":  true,
		"user":     identity.Username,
		"is_admin": identity.Admin,
		"home":     identity.Home,
	})
}

// handleLogout invalidates the current session.
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	token := s.getSessionToken(r)
	if token != "" {
		s.sessionMgr.Remove(token)
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})

	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// handleMe returns the current session user info.
func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	token := s.getSessionToken(r)
	if token == "" {
		writeError(w, http.StatusUnauthorized, "Not authenticated")
		return
	}

	session := s.sessionMgr.Get(token)
	if session == nil {
		writeError(w, http.StatusUnauthorized, "Session expired")
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"authenticated": true,
		"username":      session.Username,
		"uid":           session.UID,
		"home":          session.Home,
		"is_admin":      session.IsSudoer,
	})
}

// handleMetrics returns current system metrics.
func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	snapshot, err := s.metricsCollector.Collect()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, snapshot)
}

// handleMetricsStream provides SSE-based metrics streaming.
func (s *Server) handleMetricsStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	token := s.getSessionToken(r)
	if token == "" {
		writeError(w, http.StatusUnauthorized, "Not authenticated")
		return
	}
	if s.sessionMgr.Get(token) == nil {
		writeError(w, http.StatusUnauthorized, "Session expired")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "Streaming not supported")
		return
	}

	// A stream outlives the server-wide WriteTimeout, so lift the deadline for it.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})

	// Send initial snapshot
	snapshot, _ := s.metricsCollector.Collect()
	data, _ := json.Marshal(snapshot)
	fmt.Fprintf(w, "data: %s\n\n", data)
	flusher.Flush()

	// Stream updates until client disconnects
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			snapshot, _ := s.metricsCollector.Collect()
			data, _ := json.Marshal(snapshot)
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		}
	}
}

// handlePackages lists or searches packages.
func (s *Server) handlePackages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	query := r.URL.Query().Get("q")
	var pkgs []packages.Package
	var err error

	if query != "" {
		pkgs, err = s.pkgManager.Search(query)
	} else {
		pkgs, err = s.pkgManager.List()
	}

	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"packages": pkgs,
		"manager":  s.pkgManager.Detected().Name,
	})
}

// handlePackagesUpdate refreshes package repositories.
func (s *Server) handlePackagesUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	result := s.pkgManager.Update()
	writeJSON(w, http.StatusOK, result)
}

// handlePackagesUpgrade upgrades packages.
func (s *Server) handlePackagesUpgrade(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		Packages []string `json:"packages"`
	}
	body, _ := ioutil.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	result := s.pkgManager.Upgrade(req.Packages)
	writeJSON(w, http.StatusOK, result)
}

// handlePackagesSearch searches for packages.
func (s *Server) handlePackagesSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	query := r.URL.Query().Get("q")
	if query == "" {
		writeError(w, http.StatusBadRequest, "Missing query parameter 'q'")
		return
	}

	pkgs, err := s.pkgManager.Search(query)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"packages": pkgs})
}

// handlePackagesUpdates checks for available updates.
func (s *Server) handlePackagesUpdates(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	pkgs, err := s.pkgManager.CheckUpdates()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"updates": pkgs,
		"count":   len(pkgs),
	})
}

// handleFilesBrowse lists directory contents.
func (s *Server) handleFilesBrowse(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	fm, err := s.filesFor(r)
	if err != nil {
		writeError(w, http.StatusForbidden, "Home directory is not accessible")
		return
	}

	path := r.URL.Query().Get("path")
	if path == "" {
		path = fm.Root()
	}

	response, err := fm.Browse(path)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, response)
}

// handleFilesRead reads a file's contents.
func (s *Server) handleFilesRead(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	path := r.URL.Query().Get("path")
	if path == "" {
		writeError(w, http.StatusBadRequest, "Missing path parameter")
		return
	}

	fm, err := s.filesFor(r)
	if err != nil {
		writeError(w, http.StatusForbidden, "Home directory is not accessible")
		return
	}

	data, err := fm.ReadFile(path)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(data)
}

// handleFilesWrite writes content to a file.
func (s *Server) handleFilesWrite(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	body, _ := ioutil.ReadAll(r.Body)
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if err := s.fileManager.WriteFile(req.Path, []byte(req.Content)); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// handleFilesCreate creates a new file.
func (s *Server) handleFilesCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		Path string `json:"path"`
	}
	body, _ := ioutil.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	if err := s.fileManager.CreateFile(req.Path); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// handleFilesMkdir creates a new directory.
func (s *Server) handleFilesMkdir(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		Path string `json:"path"`
	}
	body, _ := ioutil.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	if err := s.fileManager.CreateDir(req.Path); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// handleFilesDelete removes a file or directory.
func (s *Server) handleFilesDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete && r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		Path string `json:"path"`
	}
	body, _ := ioutil.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	if err := s.fileManager.Delete(req.Path); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// handleFilesRename renames a file or directory.
func (s *Server) handleFilesRename(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		OldPath string `json:"old_path"`
		NewPath string `json:"new_path"`
	}
	body, _ := ioutil.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	if err := s.fileManager.Rename(req.OldPath, req.NewPath); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// handleFilesCopy copies a file.
func (s *Server) handleFilesCopy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		Src string `json:"src"`
		Dst string `json:"dst"`
	}
	body, _ := ioutil.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	if err := s.fileManager.Copy(req.Src, req.Dst); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// handleFilesChmod changes file permissions.
func (s *Server) handleFilesChmod(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		Path string `json:"path"`
		Mode string `json:"mode"`
	}
	body, _ := ioutil.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	if err := s.fileManager.ChangeMode(req.Path, req.Mode); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// handleFilesChown changes file owner/group.
func (s *Server) handleFilesChown(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		Path string `json:"path"`
		UID  int    `json:"uid"`
		GID  int    `json:"gid"`
	}
	body, _ := ioutil.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	if err := s.fileManager.ChangeOwner(req.Path, req.UID, req.GID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// handleFilesUpload handles file upload.
func (s *Server) handleFilesUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	destDir := r.FormValue("dest")
	if destDir == "" {
		destDir = "/"
	}

	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "Failed to parse multipart form")
		return
	}

	for _, files := range r.MultipartForm.File {
		for _, fheader := range files {
			f, err := fheader.Open()
			if err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			if err := s.fileManager.UploadFile(f, fheader, destDir); err != nil {
				f.Close()
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			f.Close()
		}
	}

	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// handleFilesDownload downloads a file.
func (s *Server) handleFilesDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	path := r.URL.Query().Get("path")
	if path == "" {
		writeError(w, http.StatusBadRequest, "Missing path parameter")
		return
	}

	fm, err := s.filesFor(r)
	if err != nil {
		writeError(w, http.StatusForbidden, "Home directory is not accessible")
		return
	}

	data, contentType, err := fm.DownloadFile(path)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(path)}))
	w.Write(data)
}

// handleFilesPinned returns pinned directories.
func (s *Server) handleFilesPinned(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	fm, err := s.filesFor(r)
	if err != nil {
		writeError(w, http.StatusForbidden, "Home directory is not accessible")
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"pinned": fm.GetPinned(),
	})
}

// handleFilesPinnedAdd adds a pinned directory.
func (s *Server) handleFilesPinnedAdd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		Path string `json:"path"`
	}
	body, _ := ioutil.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	s.fileManager.AddPinned(req.Path)
	s.fileManager.SavePinned()

	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// handleFilesPinnedRemove removes a pinned directory.
func (s *Server) handleFilesPinnedRemove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		Path string `json:"path"`
	}
	body, _ := ioutil.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	s.fileManager.RemovePinned(req.Path)
	s.fileManager.SavePinned()

	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// handleDisksList lists block devices.
func (s *Server) handleDisksList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	devices, err := s.diskManager.ListBlockDevices()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"devices": devices})
}

// handleDisksUsage returns filesystem usage.
func (s *Server) handleDisksUsage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	usage, err := s.diskManager.ListDiskUsage()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"usage": usage})
}

// handleDisksMount mounts a device.
func (s *Server) handleDisksMount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		Device     string `json:"device"`
		MountPoint string `json:"mount_point"`
	}
	body, _ := ioutil.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	if err := s.diskManager.Mount(req.Device, req.MountPoint); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// handleDisksUnmount unmounts a device.
func (s *Server) handleDisksUnmount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		MountPoint string `json:"mount_point"`
	}
	body, _ := ioutil.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	if err := s.diskManager.Unmount(req.MountPoint); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// handleDisksFstab manages /etc/fstab entries.
func (s *Server) handleDisksFstab(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		entries, err := s.diskManager.ListFstab()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"entries": entries})
		return
	}

	if r.Method == http.MethodPost {
		var req disks.FstabEntry
		body, _ := ioutil.ReadAll(r.Body)
		json.Unmarshal(body, &req)

		if err := s.diskManager.AddFstabEntry(req); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"success": true})
		return
	}

	if r.Method == http.MethodDelete {
		var req struct {
			MountPoint string `json:"mount_point"`
		}
		body, _ := ioutil.ReadAll(r.Body)
		json.Unmarshal(body, &req)

		if err := s.diskManager.RemoveFstabEntry(req.MountPoint); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"success": true})
		return
	}

	writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
}

// handleUsers lists or manages users.
func (s *Server) handleUsers(w http.ResponseWriter, r *http.Request) {
	includeSystem := r.URL.Query().Get("include_system") == "true"

	switch r.Method {
	case http.MethodGet:
		users, err := s.userManager.ListUsers(includeSystem)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"users": users})

	case http.MethodPost:
		var req struct {
			Username string   `json:"username"`
			Password string   `json:"password"`
			Shell    string   `json:"shell"`
			HomeDir  string   `json:"home_dir"`
			Groups   []string `json:"groups"`
		}
		body, _ := ioutil.ReadAll(r.Body)
		json.Unmarshal(body, &req)

		if err := s.userManager.CreateUser(req.Username, req.Password, req.Shell, req.HomeDir, req.Groups); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"success": true})

	case http.MethodDelete:
		var req struct {
			Username     string `json:"username"`
			RemoveHome   bool   `json:"remove_home"`
		}
		body, _ := ioutil.ReadAll(r.Body)
		json.Unmarshal(body, &req)

		if err := s.userManager.DeleteUser(req.Username, req.RemoveHome); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"success": true})

	case http.MethodPut:
		var req struct {
			Username string `json:"username"`
			Shell    string `json:"shell"`
			Password string `json:"password"`
		}
		body, _ := ioutil.ReadAll(r.Body)
		json.Unmarshal(body, &req)

		if req.Shell != "" {
			if err := s.userManager.SetShell(req.Username, req.Shell); err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
		if req.Password != "" {
			if err := s.userManager.SetPassword(req.Username, req.Password); err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]bool{"success": true})

	default:
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

// handleUserGroups returns all system groups.
func (s *Server) handleUserGroups(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	groups, err := s.userManager.ListGroups()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"groups": groups})
}

// handleDockerInfo returns Docker Engine information.
func (s *Server) handleDockerInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	info, err := s.dockerManager.Info()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, info)
}

// handleDockerContainers lists containers.
func (s *Server) handleDockerContainers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	all := r.URL.Query().Get("all") == "true"
	containers, err := s.dockerManager.ListContainers(all)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"containers": containers})
}

// handleDockerStart starts a container.
func (s *Server) handleDockerStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		ID string `json:"id"`
	}
	body, _ := ioutil.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	result := s.dockerManager.StartContainer(req.ID)
	writeJSON(w, http.StatusOK, result)
}

// handleDockerStop stops a container.
func (s *Server) handleDockerStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		ID string `json:"id"`
	}
	body, _ := ioutil.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	result := s.dockerManager.StopContainer(req.ID)
	writeJSON(w, http.StatusOK, result)
}

// handleDockerRestart restarts a container.
func (s *Server) handleDockerRestart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		ID string `json:"id"`
	}
	body, _ := ioutil.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	result := s.dockerManager.RestartContainer(req.ID)
	writeJSON(w, http.StatusOK, result)
}

// handleDockerLogs returns container logs.
func (s *Server) handleDockerLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	id := r.URL.Query().Get("id")
	tail := 100
	if t := r.URL.Query().Get("tail"); t != "" {
		fmt.Sscanf(t, "%d", &tail)
	}
	since := r.URL.Query().Get("since")

	logs, err := s.dockerManager.GetContainerLogs(id, tail, since)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.Header().Set("Content-Type", "text/plain")
	w.Write([]byte(logs))
}

// handleSettings gets or updates application settings.
func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ui": map[string]interface{}{
				"title":        s.cfg.UI.Title,
				"accent_color": s.cfg.UI.AccentColor,
				"dark_mode":    s.cfg.UI.DarkMode,
			},
			"server": map[string]interface{}{
				"port": s.cfg.Server.Port,
			},
			"auth": map[string]interface{}{
				"session_timeout": s.cfg.Auth.SessionTimeout,
			},
		})
		return
	}

	if r.Method == http.MethodPost {
		var req struct {
			Title        string `json:"title"`
			AccentColor  string `json:"accent_color"`
			DarkMode     bool   `json:"dark_mode"`
			Port         string `json:"port"`
			SessionTimeout int   `json:"session_timeout"`
		}
		body, _ := ioutil.ReadAll(r.Body)
		if err := json.Unmarshal(body, &req); err != nil {
			writeError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		if req.Title != "" {
			s.cfg.UI.Title = req.Title
		}
		if req.AccentColor != "" {
			s.cfg.UI.AccentColor = req.AccentColor
		}
		s.cfg.UI.DarkMode = req.DarkMode
		if req.Port != "" {
			s.cfg.Server.Port = req.Port
		}
		if req.SessionTimeout > 0 {
			s.cfg.Auth.SessionTimeout = req.SessionTimeout
		}

		if err := s.cfg.Save("/etc/homeserver-ui/config.json"); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}

		writeJSON(w, http.StatusOK, map[string]bool{"success": true})
		return
	}

	writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
}

// handleWebSocket handles WebSocket upgrade requests using stdlib.
func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "websocket endpoint is not implemented", http.StatusNotImplemented)
}

// Shutdown gracefully shuts down the server and closes WebSocket connections.
func (s *Server) Shutdown(ctx context.Context) error {
	if s.httpServer != nil {
		return s.httpServer.Shutdown(ctx)
	}

	for client := range s.wsClients {
		// client is http.ResponseWriter, can't Close directly
		// The connection was hijacked, so we need to handle it differently
		// For now, just clear the map
		_ = client
	}
	return nil
}

// clientIP returns the TCP peer address. X-Forwarded-For is deliberately not
// trusted: it is client-controlled and would let an attacker dodge the login
// rate limit.
func (s *Server) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func (s *Server) allowLoginAttempt(r *http.Request) bool {
	ip := s.clientIP(r)
	now := time.Now()

	s.loginMu.Lock()
	defer s.loginMu.Unlock()

	if until, ok := s.blockedUntil[ip]; ok && now.Before(until) {
		return false
	}
	if until, ok := s.blockedUntil[ip]; ok && !now.Before(until) {
		delete(s.blockedUntil, ip)
		s.failedLogins[ip] = 0
	}

	return true
}

func (s *Server) recordFailedLogin(r *http.Request) {
	ip := s.clientIP(r)
	now := time.Now()

	s.loginMu.Lock()
	defer s.loginMu.Unlock()

	s.failedLogins[ip]++
	if s.failedLogins[ip] >= 5 {
		s.blockedUntil[ip] = now.Add(5 * time.Minute)
		s.failedLogins[ip] = 0
	}
}

func (s *Server) clearFailedLogin(r *http.Request) {
	ip := s.clientIP(r)

	s.loginMu.Lock()
	defer s.loginMu.Unlock()

	delete(s.failedLogins, ip)
	delete(s.blockedUntil, ip)
}