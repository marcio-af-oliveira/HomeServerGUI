package server

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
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
	"github.com/marcio-af-oliveira/HomeServerGUI/internal/services"
	"github.com/marcio-af-oliveira/HomeServerGUI/internal/terminal"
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
	serviceManager   *services.Manager
	pins             *files.Pins
	diskManager      *disks.Manager
	userManager      *users.Manager
	dockerManager    *docker.Manager
	terminals        *terminal.Manager
	wsClients        map[http.ResponseWriter]bool
	httpServer       *http.Server
	bgCancel         context.CancelFunc
	cfgMu            sync.RWMutex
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
		serviceManager:  services.NewManager(),
		pins:            files.NewPins("/etc/homeserver-ui/pinned.json"),
		diskManager:     disks.NewManager(),
		userManager:     users.NewManager(),
		dockerManager:   docker.NewManager(cfg.Docker.Host, cfg.Docker.Enabled),
		terminals:       terminal.NewManager(),
		wsClients:       make(map[http.ResponseWriter]bool),
		failedLogins:    make(map[string]int),
		blockedUntil:    make(map[string]time.Time),
	}

	s.pins.Load()
	return s, nil
}

// Start starts the HTTP server.
func (s *Server) Start(addr string) error {
	mux := http.NewServeMux()

	// Auth routes and public branding (the only routes reachable without a session)
	mux.HandleFunc("/api/auth/login", s.handleLogin)
	mux.HandleFunc("/api/auth/logout", s.handleLogout)
	mux.HandleFunc("/api/auth/me", s.handleMe)
	mux.HandleFunc("/api/branding", s.handleBranding)

	// Metrics routes
	mux.HandleFunc("/api/metrics", s.handleMetrics)
	mux.HandleFunc("/api/metrics/stream", s.handleMetricsStream)

	// Package routes
	mux.HandleFunc("/api/packages", s.handlePackages)
	mux.HandleFunc("/api/packages/update", s.allow(s.handlePackagesUpdate, packageGroups...))
	mux.HandleFunc("/api/packages/upgrade", s.allow(s.handlePackagesUpgrade, packageGroups...))
	mux.HandleFunc("/api/packages/clean", s.allow(s.handlePackagesClean, packageGroups...))
	mux.HandleFunc("/api/packages/search", s.handlePackagesSearch)
	mux.HandleFunc("/api/packages/updates", s.handlePackagesUpdates)
	mux.HandleFunc("/api/packages/status", s.handlePackagesStatus)

	// File routes
	mux.HandleFunc("/api/files/browse", s.handleFilesBrowse)
	mux.HandleFunc("/api/files/read", s.handleFilesRead)
	mux.HandleFunc("/api/files/write", s.handleFilesWrite)
	mux.HandleFunc("/api/files/create", s.handleFilesCreate)
	mux.HandleFunc("/api/files/mkdir", s.handleFilesMkdir)
	mux.HandleFunc("/api/files/delete", s.handleFilesDelete)
	mux.HandleFunc("/api/files/rename", s.handleFilesRename)
	mux.HandleFunc("/api/files/copy", s.handleFilesCopy)
	mux.HandleFunc("/api/files/move", s.handleFilesMove)
	mux.HandleFunc("/api/files/chmod", s.handleFilesChmod)
	mux.HandleFunc("/api/files/chown", s.handleFilesChown)
	mux.HandleFunc("/api/files/upload", s.handleFilesUpload)
	mux.HandleFunc("/api/files/download", s.handleFilesDownload)
	mux.HandleFunc("/api/files/pinned", s.handleFilesPinned)
	mux.HandleFunc("/api/files/pinned/add", s.handleFilesPinnedAdd)
	mux.HandleFunc("/api/files/pinned/remove", s.handleFilesPinnedRemove)

	// Disk routes
	mux.HandleFunc("/api/disks", s.handleDisksList)
	mux.HandleFunc("/api/disks/usage", s.handleDisksUsage)
	mux.HandleFunc("/api/disks/mount", s.privileged(s.handleDisksMount))
	mux.HandleFunc("/api/disks/unmount", s.privileged(s.handleDisksUnmount))
	mux.HandleFunc("/api/disks/fstab", s.handleDisksFstab)
	mux.HandleFunc("/api/disks/partition/create", s.privileged(s.handleDisksCreatePartition))
	mux.HandleFunc("/api/disks/partition/delete", s.privileged(s.handleDisksDeletePartition))
	mux.HandleFunc("/api/disks/partition/format", s.privileged(s.handleDisksFormatPartition))
	mux.HandleFunc("/api/disks/partition/label", s.privileged(s.handleDisksSetLabel))
	mux.HandleFunc("/api/disks/partition/name", s.privileged(s.handleDisksSetPartName))
	mux.HandleFunc("/api/disks/tools", s.handleDisksTools)
	mux.HandleFunc("/api/disks/permissions", s.privileged(s.handleDisksPermissions))

	// User routes
	mux.HandleFunc("/api/users", s.handleUsers)
	mux.HandleFunc("/api/users/groups", s.handleUserGroups)

	// Docker routes (members of the docker group already control Docker from a shell)
	mux.HandleFunc("/api/docker/info", s.allow(s.handleDockerInfo, dockerGroups...))
	mux.HandleFunc("/api/docker/containers", s.allow(s.handleDockerContainers, dockerGroups...))
	mux.HandleFunc("/api/docker/containers/start", s.allow(s.handleDockerStart, dockerGroups...))
	mux.HandleFunc("/api/docker/containers/stop", s.allow(s.handleDockerStop, dockerGroups...))
	mux.HandleFunc("/api/docker/containers/restart", s.allow(s.handleDockerRestart, dockerGroups...))
	mux.HandleFunc("/api/docker/containers/logs", s.allow(s.handleDockerLogs, dockerGroups...))

	// Settings routes
	mux.HandleFunc("/api/settings", s.handleSettings)

	// System routes
	mux.HandleFunc("/api/system/reboot-required", s.handleRebootStatus)
	mux.HandleFunc("/api/system/reboot", s.allow(s.handleReboot, rebootGroups...))
	mux.HandleFunc("/api/system/shutdown", s.allow(s.handleShutdown, rebootGroups...))
	mux.HandleFunc("/api/system/network", s.handleSystemNetwork)

	// Systemd services
	mux.HandleFunc("/api/services", s.handleServices)
	mux.HandleFunc("/api/services/", s.handleServiceSubresource)

	// Terminal (interactive shell as the signed-in user)
	mux.HandleFunc("/api/terminal", s.handleTerminalCreate)
	mux.HandleFunc("/api/terminal/stream", s.handleTerminalStream)
	mux.HandleFunc("/api/terminal/input", s.handleTerminalInput)
	mux.HandleFunc("/api/terminal/resize", s.handleTerminalResize)

	// WebSocket
	mux.HandleFunc("/ws", s.handleWebSocket)

	// Serve frontend (SPA fallback)
	mux.Handle("/", http.HandlerFunc(s.serveFrontend))

	handler := s.corsMiddleware(s.loggingMiddleware(s.authMiddleware(mux)))

	bgCtx, cancel := context.WithCancel(context.Background())
	s.bgCancel = cancel
	s.pkgManager.StartAutoCheck(bgCtx, func() time.Duration {
		s.cfgMu.RLock()
		defer s.cfgMu.RUnlock()
		return time.Duration(s.cfg.Packages.CheckIntervalMinutes) * time.Minute
	})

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

type ctxKey struct{}

// sessionFrom returns the session attached by authMiddleware.
func sessionFrom(r *http.Request) *auth.Session {
	sess, _ := r.Context().Value(ctxKey{}).(*auth.Session)
	return sess
}

// sessionFor returns the live session for a request, or the HTTP status and
// message to reject it with. The account is re-checked on every request, so a
// session cannot outlive a deleted account.
func (s *Server) sessionFor(r *http.Request) (*auth.Session, int, string) {
	token := s.getSessionToken(r)
	if token == "" {
		return nil, http.StatusUnauthorized, "Not authenticated"
	}
	sess := s.sessionMgr.Get(token)
	if sess == nil {
		return nil, http.StatusUnauthorized, "Session expired"
	}
	if !s.authVerifier.AccountValid(sess.Username, sess.UID) {
		s.sessionMgr.Remove(token)
		return nil, http.StatusUnauthorized, "This account no longer exists"
	}
	return sess, 0, ""
}

// Groups that grant a capability in addition to the root group, which grants
// all of them.
var (
	// Docker: the docker group is root-equivalent on the host by design.
	dockerGroups = []string{"docker"}
	// Packages: sudo/wheel members can already run apt/dnf as root.
	packageGroups = []string{"sudo", "wheel"}
)

// can reports whether the signed-in user is in the root group or any of the
// given groups. Files are different: they are accessed as the user itself.
func (s *Server) can(r *http.Request, groups ...string) bool {
	sess := sessionFrom(r)
	if sess == nil {
		return false
	}
	if s.authVerifier.IsPrivilegedUser(sess.Username) {
		return true
	}
	for _, g := range groups {
		if s.authVerifier.InGroup(sess.Username, g) {
			return true
		}
	}
	return false
}

// requireGroups answers 403 unless the user is in the root group or one of the
// given groups.
func (s *Server) requireGroups(w http.ResponseWriter, r *http.Request, groups ...string) bool {
	if s.can(r, groups...) {
		return true
	}
	need := "root, sudo or wheel (or UID 0)"
	if len(groups) > 0 {
		need = "root/sudo/wheel (or UID 0) or the " + strings.Join(groups, "/") + " group"
	}
	writeError(w, http.StatusForbidden, "You don't have permission to do this: it requires membership of "+need)
	return false
}

func (s *Server) requirePrivileged(w http.ResponseWriter, r *http.Request) bool {
	return s.requireGroups(w, r)
}

// allow restricts a whole route to the root group plus the given groups.
func (s *Server) allow(h http.HandlerFunc, groups ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.requireGroups(w, r, groups...) {
			h(w, r)
		}
	}
}

// privileged restricts a whole route to root-group members.
func (s *Server) privileged(h http.HandlerFunc) http.HandlerFunc {
	return s.allow(h)
}

// authMiddleware requires a valid session for every API route and the
// websocket, except the login endpoints and the public branding. New routes
// are protected by default.
func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		protected := (strings.HasPrefix(p, "/api/") && !strings.HasPrefix(p, "/api/auth/") && p != "/api/branding") || p == "/ws"
		if protected {
			sess, status, msg := s.sessionFor(r)
			if status != 0 {
				writeError(w, status, msg)
				return
			}
			r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess))
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) getSessionToken(r *http.Request) string {
	name := s.sessionCookieName()
	cookie, err := r.Cookie(name)
	if err == nil {
		return cookie.Value
	}
	// Legacy fallback for older deployments.
	legacy, legacyErr := r.Cookie("session")
	if legacyErr != nil {
		return ""
	}
	return legacy.Value
}

func (s *Server) sessionCookieName() string {
	name := strings.TrimSpace(s.cfg.Auth.SessionCookieName)
	if name == "" {
		instance := strings.TrimSpace(s.cfg.UI.Title)
		if instance == "" {
			instance = strings.TrimSpace(s.cfg.Server.Host)
		}
		if instance == "" {
			instance = "homeserver"
		}

		instance = strings.ToLower(instance)
		slug := strings.Builder{}
		lastUnderscore := false
		for _, r := range instance {
			switch {
			case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
				slug.WriteRune(r)
				lastUnderscore = false
			default:
				if !lastUnderscore {
					slug.WriteByte('_')
					lastUnderscore = true
				}
			}
		}
		base := strings.Trim(slug.String(), "_")
		if base == "" {
			base = "instance"
		}

		h := fnv.New32a()
		_, _ = h.Write([]byte(s.cfg.Server.Host + "|" + s.cfg.Server.Port + "|" + s.cfg.UI.Title))
		return fmt.Sprintf("hsui_%s_%08x", base, h.Sum32())
	}
	return name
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

	identity, err := s.authVerifier.Authenticate(req.Username, req.Password)
	if err != nil {
		log.Printf("auth: failed login for %q from %s: %v", req.Username, s.clientIP(r), err)
		s.recordFailedLogin(r)
		time.Sleep(400 * time.Millisecond)
		if errors.Is(err, auth.ErrAccountDisabled) {
			writeError(w, http.StatusUnauthorized, "This account has no usable password (it is locked or expired)")
			return
		}
		writeError(w, http.StatusUnauthorized, "Invalid username or password")
		return
	}
	if !s.authVerifier.IsPrivilegedUser(identity.Username) {
		log.Printf("auth: rejected non-privileged login for %q from %s", identity.Username, s.clientIP(r))
		s.recordFailedLogin(r)
		time.Sleep(400 * time.Millisecond)
		writeError(w, http.StatusForbidden, "This account is valid but not allowed here: membership of root, sudo or wheel (or UID 0) is required")
		return
	}
	s.clearFailedLogin(r)

	session := s.sessionMgr.Create(identity)
	if session == nil {
		writeError(w, http.StatusInternalServerError, "Failed to create session")
		return
	}
	log.Printf("auth: %s logged in from %s", identity.Username, s.clientIP(r))

	secureCookie := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")

	http.SetCookie(w, &http.Cookie{
		Name:     s.sessionCookieName(),
		Value:    session.Token(),
		Path:     "/",
		HttpOnly: true,
		Secure:   secureCookie,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   s.cfg.Auth.SessionTimeout,
	})

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"user":    identity.Username,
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
		Name:     s.sessionCookieName(),
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})

	// Also clear the legacy cookie name from older versions.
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

	session, status, msg := s.sessionFor(r)
	if session == nil {
		writeError(w, status, msg)
		return
	}

	// This route is outside authMiddleware, so attach the session for can().
	r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, session))
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"authenticated": true,
		"username":      session.Username,
		"home":          session.Home,
		"privileged":    s.can(r),
		"docker":        s.can(r, dockerGroups...),
		"packages":      s.can(r, packageGroups...),
		"reboot":        s.can(r, rebootGroups...),
		"shutdown":      s.can(r, rebootGroups...),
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

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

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

	if s.wantsPackageStream(r) {
		s.handlePackagesUpdateStream(w)
		return
	}

	// Package operations can take minutes; don't cut the response at WriteTimeout.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})

	result := s.pkgManager.Update()
	s.pkgManager.RefreshStatus(false)
	writeJSON(w, http.StatusOK, result)
}

type packageUpgradeRequest struct {
	Packages []string `json:"packages"`
	// Refresh first fetches the package lists, so "update all" upgrades
	// against the newest index. Ignored when specific packages are named.
	Refresh bool `json:"refresh"`
}

// handlePackagesUpgrade upgrades packages.
func (s *Server) handlePackagesUpgrade(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req packageUpgradeRequest
	if !decodeJSONBody(w, r, 1<<20, &req) {
		return
	}

	if s.wantsPackageStream(r) {
		s.handlePackagesUpgradeStream(w, req)
		return
	}

	// Package operations can take minutes; don't cut the response at WriteTimeout.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})

	var refreshOutput string
	if req.Refresh && len(req.Packages) == 0 {
		upd := s.pkgManager.Update()
		if !upd.Success {
			s.pkgManager.RefreshStatus(false)
			upd.Error = "Refreshing the package lists failed: " + upd.Error
			writeJSON(w, http.StatusOK, upd)
			return
		}
		refreshOutput = strings.TrimSpace(upd.Output)
	}

	result := s.pkgManager.Upgrade(req.Packages)
	if refreshOutput != "" {
		result.Output = refreshOutput + "\n\n" + result.Output
	}
	packages.InvalidateRebootCache()
	s.pkgManager.RefreshStatus(false)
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

// handlePackagesUpdates returns the update status cached by the background
// check, so the page can show it instantly.
func (s *Server) handlePackagesUpdates(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	s.cfgMu.RLock()
	interval := s.cfg.Packages.CheckIntervalMinutes
	s.cfgMu.RUnlock()

	writeJSON(w, http.StatusOK, struct {
		packages.UpdateStatus
		IntervalMinutes int `json:"interval_minutes"`
	}{s.pkgManager.Status(), interval})
}

// handlePackagesStatus returns lightweight cached package update metadata,
// without listing all packages.
func (s *Server) handlePackagesStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	st := s.pkgManager.Status()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"updates_available_count": st.Count,
		"checking":                st.Checking,
		"checked_at":              st.CheckedAt,
		"error":                   st.Error,
	})
}

// actorFor returns the Linux account file operations run as: the signed-in
// user. Their permissions, not the server's, decide what is allowed.
func (s *Server) actorFor(w http.ResponseWriter, r *http.Request) (*files.Actor, bool) {
	sess := sessionFrom(r)
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "Not authenticated")
		return nil, false
	}
	actor, err := files.NewActor(sess.Username)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "This account no longer exists")
		return nil, false
	}
	return actor, true
}

// writeFileError maps a failed file operation to an HTTP status.
func writeFileError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	msg := err.Error()
	var fe *files.Error
	if errors.As(err, &fe) {
		switch fe.Kind {
		case files.KindPermission:
			status = http.StatusForbidden
		case files.KindNotFound:
			status = http.StatusNotFound
		case files.KindExists:
			status = http.StatusConflict
		case files.KindInvalid:
			status = http.StatusBadRequest
		}
	}
	writeError(w, status, msg)
}

// lazyWriter sends response headers only once the first byte of a streamed
// download is ready, so a failure before that can still be reported as JSON.
type lazyWriter struct {
	w       http.ResponseWriter
	start   func()
	started bool
}

func (l *lazyWriter) begin() {
	if !l.started {
		l.started = true
		l.start()
	}
}

func (l *lazyWriter) Write(p []byte) (int, error) {
	l.begin()
	return l.w.Write(p)
}

// handleFilesBrowse lists directory contents.
func (s *Server) handleFilesBrowse(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	path := r.URL.Query().Get("path")
	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}

	// Without a path, start at the root of the server, or at the user's home
	// directory when the root cannot be listed.
	candidates := []string{path}
	if path == "" {
		candidates = []string{"/"}
		if home := sessionFrom(r).Home; home != "" && home != "/" {
			candidates = append(candidates, home)
		}
	}

	var out []byte
	var err error
	for _, p := range candidates {
		if out, err = actor.Output(r.Context(), "browse", p); err == nil {
			break
		}
	}
	if err != nil {
		writeFileError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Write(out)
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

	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}
	data, err := actor.Output(r.Context(), "read", path)
	if err != nil {
		writeFileError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"path":    path,
		"content": string(data),
		"size":    len(data),
	})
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
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid or too large request body")
		return
	}

	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}
	if err := actor.Exec(r.Context(), strings.NewReader(req.Content), nil, "write", req.Path); err != nil {
		writeFileError(w, err)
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
	body, _ := io.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}
	if err := actor.Run(r.Context(), "create", req.Path); err != nil {
		writeFileError(w, err)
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
	body, _ := io.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}
	if err := actor.Run(r.Context(), "mkdir", req.Path); err != nil {
		writeFileError(w, err)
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
	body, _ := io.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}
	if err := actor.Run(r.Context(), "delete", req.Path); err != nil {
		writeFileError(w, err)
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
	body, _ := io.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}
	if err := actor.Run(r.Context(), "rename", req.OldPath, req.NewPath); err != nil {
		writeFileError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// handleFilesCopy copies a file or directory tree.
func (s *Server) handleFilesCopy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		Src string `json:"src"`
		Dst string `json:"dst"`
	}
	body, _ := io.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}
	if err := actor.Run(r.Context(), "copy", req.Src, req.Dst); err != nil {
		writeFileError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// handleFilesMove moves a file or directory, possibly across filesystems.
func (s *Server) handleFilesMove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		Src string `json:"src"`
		Dst string `json:"dst"`
	}
	body, _ := io.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}
	if err := actor.Run(r.Context(), "move", req.Src, req.Dst); err != nil {
		writeFileError(w, err)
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
	body, _ := io.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}
	if err := actor.Run(r.Context(), "chmod", req.Path, req.Mode); err != nil {
		writeFileError(w, err)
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
	body, _ := io.ReadAll(r.Body)
	json.Unmarshal(body, &req)

	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}
	if err := actor.Run(r.Context(), "chown", req.Path, strconv.Itoa(req.UID), strconv.Itoa(req.GID)); err != nil {
		writeFileError(w, err)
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

	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}

	for _, headers := range r.MultipartForm.File {
		for _, fheader := range headers {
			f, err := fheader.Open()
			if err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			if err := actor.Exec(r.Context(), f, nil, "upload", destDir, fheader.Filename); err != nil {
				f.Close()
				writeFileError(w, err)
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

	actor, ok := s.actorFor(w, r)
	if !ok {
		return
	}

	// Downloads can outlive the server-wide WriteTimeout.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})

	out := &lazyWriter{w: w, start: func() {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(path)}))
	}}
	if err := actor.Exec(r.Context(), nil, out, "cat", path); err != nil {
		if !out.started {
			writeFileError(w, err)
		}
		return
	}
	out.begin() // an empty file never wrote a byte
}

// handleFilesPinned returns the signed-in user's pinned folders.
func (s *Server) handleFilesPinned(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"pinned": s.pins.Get(sessionFrom(r).Username),
	})
}

// handleFilesPinnedAdd pins a folder for the signed-in user.
func (s *Server) handleFilesPinnedAdd(w http.ResponseWriter, r *http.Request) {
	s.changePins(w, r, s.pins.Add)
}

// handleFilesPinnedRemove unpins a folder for the signed-in user.
func (s *Server) handleFilesPinnedRemove(w http.ResponseWriter, r *http.Request) {
	s.changePins(w, r, s.pins.Remove)
}

func (s *Server) changePins(w http.ResponseWriter, r *http.Request, change func(username, path string) error) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		Path string `json:"path"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	user := sessionFrom(r).Username
	if err := change(user, req.Path); err != nil {
		writeFileError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"pinned": s.pins.Get(user)})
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
	body, _ := io.ReadAll(r.Body)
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
	body, _ := io.ReadAll(r.Body)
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
		if !s.requirePrivileged(w, r) {
			return
		}
		var req disks.FstabEntry
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &req)

		if err := s.diskManager.AddFstabEntry(req); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"success": true})
		return
	}

	if r.Method == http.MethodDelete {
		if !s.requirePrivileged(w, r) {
			return
		}
		var req struct {
			MountPoint string `json:"mount_point"`
		}
		body, _ := io.ReadAll(r.Body)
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

	// Listing is read-only (/etc/passwd is world-readable); changes need the root group.
	if r.Method != http.MethodGet && !s.requirePrivileged(w, r) {
		return
	}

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
		body, _ := io.ReadAll(r.Body)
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
		body, _ := io.ReadAll(r.Body)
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
		body, _ := io.ReadAll(r.Body)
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
	body, _ := io.ReadAll(r.Body)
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
	body, _ := io.ReadAll(r.Body)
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
	body, _ := io.ReadAll(r.Body)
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

// handleBranding returns the title and accent colour. It is public so the
// login page can use them; nothing sensitive is exposed.
func (s *Server) handleBranding(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{
		"title":        s.cfg.UI.Title,
		"accent_color": s.cfg.UI.AccentColor,
	})
}

func validHexColor(c string) bool {
	if len(c) != 7 || c[0] != '#' {
		return false
	}
	_, err := strconv.ParseUint(c[1:], 16, 32)
	return err == nil
}

// handleSettings gets or updates application settings. Settings are
// server-wide, so changing them needs the root group.
func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		s.cfgMu.RLock()
		defer s.cfgMu.RUnlock()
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
				"session_timeout":     s.cfg.Auth.SessionTimeout,
				"session_cookie_name": s.cfg.Auth.SessionCookieName,
				"session_cookie_effective": s.sessionCookieName(),
			},
			"packages": map[string]interface{}{
				"check_interval_minutes": s.cfg.Packages.CheckIntervalMinutes,
			},
		})
		return
	}

	if r.Method == http.MethodPost {
		if !s.requirePrivileged(w, r) {
			return
		}

		var req struct {
			Title                string `json:"title"`
			AccentColor          string `json:"accent_color"`
			DarkMode             bool   `json:"dark_mode"`
			Port                 string `json:"port"`
			SessionTimeout       int    `json:"session_timeout"`
			PackagesCheckMinutes *int   `json:"packages_check_minutes"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		s.cfgMu.Lock()
		defer s.cfgMu.Unlock()

		// Work on a copy so a failed save leaves the running settings untouched.
		next := *s.cfg
		if title := strings.TrimSpace(req.Title); title != "" {
			if len(title) > 60 {
				writeError(w, http.StatusBadRequest, "The title can be at most 60 characters")
				return
			}
			next.UI.Title = title
		}
		if req.AccentColor != "" {
			if !validHexColor(req.AccentColor) {
				writeError(w, http.StatusBadRequest, "The accent colour must look like #3b82f6")
				return
			}
			next.UI.AccentColor = req.AccentColor
		}
		next.UI.DarkMode = req.DarkMode
		if req.Port != "" {
			if p, err := strconv.Atoi(req.Port); err != nil || p < 1 || p > 65535 {
				writeError(w, http.StatusBadRequest, "The port must be a number between 1 and 65535")
				return
			}
			next.Server.Port = req.Port
		}
		if req.SessionTimeout > 0 {
			next.Auth.SessionTimeout = req.SessionTimeout
		}
		if m := req.PackagesCheckMinutes; m != nil {
			if *m < 0 || *m > 10080 || (*m > 0 && *m < 5) {
				writeError(w, http.StatusBadRequest, "The update check interval must be 0 (off) or 5 to 10080 minutes")
				return
			}
			next.Packages.CheckIntervalMinutes = *m
		}

		if err := next.Save("/etc/homeserver-ui/config.json"); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		*s.cfg = next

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
	if s.bgCancel != nil {
		s.bgCancel()
	}
	s.terminals.CloseAll()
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