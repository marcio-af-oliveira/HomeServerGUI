package terminal

import (
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestShellFromPasswd(t *testing.T) {
	passwd := "root:x:0:0:root:/root:/bin/bash\nmarcio:x:1000:1000::/home/marcio:/usr/bin/zsh\nbrokenline\n"
	path := filepath.Join(t.TempDir(), "passwd")
	if err := os.WriteFile(path, []byte(passwd), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		username string
		want     string
	}{
		{"existing user", "marcio", "/usr/bin/zsh"},
		{"root", "root", "/bin/bash"},
		{"unknown user", "nobody-here", ""},
		{"empty username", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shellFromPasswd(path, tt.username); got != tt.want {
				t.Errorf("shellFromPasswd(%q) = %q, want %q", tt.username, got, tt.want)
			}
		})
	}

	if got := shellFromPasswd(filepath.Join(t.TempDir(), "missing"), "root"); got != "" {
		t.Errorf("missing passwd file should yield empty shell, got %q", got)
	}
	if got := ShellForUser("definitely-not-a-user-xyz"); got != "/bin/sh" {
		t.Errorf("ShellForUser fallback = %q, want /bin/sh", got)
	}
}

func TestParseUint32(t *testing.T) {
	tests := []struct {
		in      string
		want    uint32
		wantErr bool
	}{
		{"0", 0, false}, {"1000", 1000, false}, {"4294967295", 4294967295, false},
		{"-1", 0, true}, {"", 0, true}, {"abc", 0, true}, {"4294967296", 0, true},
	}
	for _, tt := range tests {
		got, err := parseUint32(tt.in)
		if (err != nil) != tt.wantErr {
			t.Errorf("parseUint32(%q) err = %v, wantErr %v", tt.in, err, tt.wantErr)
			continue
		}
		if !tt.wantErr && got != tt.want {
			t.Errorf("parseUint32(%q) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestAccountForUser(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Skip("cannot resolve current user")
	}
	acct, err := AccountForUser(me.Username)
	if err != nil {
		t.Fatalf("AccountForUser(%q): %v", me.Username, err)
	}
	if acct.Username != me.Username || acct.Home == "" {
		t.Errorf("unexpected account: %+v", acct)
	}
	if len(acct.Groups) == 0 || acct.Groups[0] != acct.GID {
		t.Errorf("primary group missing from Groups: %v", acct.Groups)
	}
	if _, err := AccountForUser("no-such-user-xyz"); err == nil {
		t.Error("expected error for unknown user")
	}
}

func TestManagerOwnerIsolation(t *testing.T) {
	m := NewManager()
	if got := m.Get("", "alice"); got != nil {
		t.Error("empty id must not resolve")
	}
	if got := m.Get("does-not-exist", "alice"); got != nil {
		t.Error("unknown id must not resolve")
	}

	// Inject a session directly to verify the owner check without a PTY.
	sess := &Session{ID: "abc", Owner: "alice"}
	m.mu.Lock()
	m.sessions["abc"] = sess
	m.mu.Unlock()

	if got := m.Get("abc", "alice"); got != sess {
		t.Error("owner must resolve their own session")
	}
	if got := m.Get("abc", "bob"); got != nil {
		t.Error("another user must NOT resolve someone else's session")
	}

	m.Remove("abc")
	if got := m.Get("abc", "alice"); got != nil {
		t.Error("removed session must not resolve")
	}
}

func TestSessionCloseIdempotent(t *testing.T) {
	sess := &Session{ID: "x", Owner: "alice"}
	sess.Close()
	sess.Close() // must not panic
	if _, err := sess.Write([]byte("ls")); err == nil {
		t.Error("Write on closed session must fail")
	}
	if err := sess.Resize(80, 24); err == nil {
		t.Error("Resize on closed session must fail")
	}
}

// TestSessionEcho spawns a real shell on a PTY and verifies round-trip IO.
func TestSessionEcho(t *testing.T) {
	if _, err := os.Stat("/dev/ptmx"); err != nil {
		t.Skip("no PTY support in this environment")
	}
	me, err := user.Current()
	if err != nil {
		t.Skip("cannot resolve current user")
	}
	acct, err := AccountForUser(me.Username)
	if err != nil {
		t.Skipf("cannot build account: %v", err)
	}

	m := NewManager()
	sess, err := m.Create(me.Username, acct, 80, 24)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	defer m.Remove(sess.ID)

	if _, err := sess.Write([]byte("echo terminal_probe_$((21+21))\n")); err != nil {
		t.Fatalf("Write: %v", err)
	}

	deadline := time.Now().Add(10 * time.Second)
	var out strings.Builder
	buf := make([]byte, 1024)
	for time.Now().Before(deadline) && !strings.Contains(out.String(), "terminal_probe_42") {
		n, err := sess.Read(buf)
		if n > 0 {
			out.Write(buf[:n])
		}
		if err != nil {
			break
		}
	}
	if !strings.Contains(out.String(), "terminal_probe_42") {
		t.Fatalf("shell output never contained the probe; got %q", out.String())
	}

	if err := sess.Resize(120, 40); err != nil {
		t.Errorf("Resize: %v", err)
	}
	if err := sess.Resize(0, 40); err == nil {
		t.Error("Resize with zero cols must fail")
	}

	m.CloseAll()
	if got := m.Get(sess.ID, me.Username); got != nil {
		t.Error("CloseAll must forget all sessions")
	}
}
