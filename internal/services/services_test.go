package services

import "testing"

func TestValidateName(t *testing.T) {
	good := []string{
		"nginx.service",
		"ssh.service",
		"getty@tty1.service",
		"getty@.service",
		"user@1000.service",
		"homeserver-ui.service",
		"a_b.c:d-e.service",
	}
	for _, name := range good {
		if err := ValidateName(name); err != nil {
			t.Errorf("ValidateName(%q) = %v, want nil", name, err)
		}
	}

	bad := []string{
		"",
		"nginx",
		"nginx.socket",
		"-nginx.service",
		"--now.service",
		"../etc/passwd.service",
		"a/b.service",
		"a..b.service",
		"a b.service",
		"a;rm -rf.service",
		"a$(id).service",
		"a\nb.service",
		".service",
		"nginx.service ",
		"dev-disk-by\\x2duuid.service",
	}
	for _, name := range bad {
		if err := ValidateName(name); err == nil {
			t.Errorf("ValidateName(%q) = nil, want an error", name)
		}
	}
}

func TestValidateAction(t *testing.T) {
	for _, a := range []string{"start", "stop", "restart", "enable", "disable"} {
		if err := ValidateAction(a); err != nil {
			t.Errorf("ValidateAction(%q) = %v, want nil", a, err)
		}
	}
	for _, a := range []string{"", "reload", "mask", "kill", "--now", "restart;id", "Start", "isolate"} {
		if err := ValidateAction(a); err == nil {
			t.Errorf("ValidateAction(%q) = nil, want an error", a)
		}
	}
}

const sampleUnitFiles = `ssh.service                      enabled  enabled
getty@.service                   enabled  enabled
systemd-fsck-root.service        static   -
bluetooth.service                disabled enabled
plymouth.service                 masked   enabled
idle.service                     disabled enabled
`

const sampleUnits = `ssh.service          loaded    active   running OpenBSD Secure Shell server
getty@tty1.service   loaded    active   running Getty on tty1
bluetooth.service    loaded    inactive dead    Bluetooth service
broken.service       loaded    failed   failed  A failing service
● odd.service        loaded    failed   failed  Has a bullet
systemd-fsck@dev-disk-by\x2duuid.service loaded active exited File System Check
not-a-unit.timer     loaded    active   waiting Not a service
`

func TestMerge(t *testing.T) {
	list := merge(parseUnitFiles(sampleUnitFiles), parseUnits(sampleUnits))

	got := map[string]Service{}
	for _, s := range list {
		got[s.Name] = s
	}

	if _, ok := got["not-a-unit.timer"]; ok {
		t.Error("a timer unit must not be listed")
	}
	for name := range got {
		if err := ValidateName(name); err != nil {
			t.Errorf("listed a service that cannot be managed: %q", name)
		}
	}

	ssh := got["ssh.service"]
	if ssh.Description != "OpenBSD Secure Shell server" || ssh.ActiveState != "active" || ssh.SubState != "running" {
		t.Errorf("ssh.service = %+v", ssh)
	}
	if !ssh.Enabled || !ssh.CanToggleAutoboot {
		t.Errorf("ssh.service should be enabled and toggleable: %+v", ssh)
	}

	bt := got["bluetooth.service"]
	if bt.Enabled || !bt.CanToggleAutoboot || bt.ActiveState != "inactive" {
		t.Errorf("bluetooth.service = %+v", bt)
	}

	static := got["systemd-fsck-root.service"]
	if static.CanToggleAutoboot || static.Enabled || static.LoadState != "not-loaded" || static.ActiveState != "inactive" {
		t.Errorf("systemd-fsck-root.service = %+v", static)
	}

	masked := got["plymouth.service"]
	if masked.LoadState != "masked" || masked.CanToggleAutoboot || masked.Enabled {
		t.Errorf("plymouth.service = %+v", masked)
	}

	inst := got["getty@tty1.service"]
	if inst.UnitFileState != "" || inst.CanToggleAutoboot || inst.ActiveState != "active" {
		t.Errorf("getty@tty1.service = %+v", inst)
	}

	if f := got["broken.service"]; f.ActiveState != "failed" || f.SubState != "failed" {
		t.Errorf("broken.service = %+v", f)
	}
	if f := got["odd.service"]; f.ActiveState != "failed" || f.Description != "Has a bullet" {
		t.Errorf("odd.service = %+v", f)
	}

	for i := 1; i < len(list); i++ {
		if list[i-1].Name > list[i].Name {
			t.Errorf("list is not sorted: %q before %q", list[i-1].Name, list[i].Name)
		}
	}
}

func TestSelfIsProtected(t *testing.T) {
	list := merge(map[string]string{SelfUnit: "enabled", "other.service": "enabled"}, nil)
	for _, s := range list {
		if s.Protected != (s.Name == SelfUnit) {
			t.Errorf("%s: Protected = %v", s.Name, s.Protected)
		}
	}
}

func TestParseShow(t *testing.T) {
	props := parseShow("Id=ssh.service\nDescription=OpenBSD Secure Shell server\nLoadState=loaded\nActiveState=active\nSubState=running\nUnitFileState=enabled\n")
	if props["Description"] != "OpenBSD Secure Shell server" || props["UnitFileState"] != "enabled" || props["SubState"] != "running" {
		t.Errorf("parseShow = %v", props)
	}
}

func TestPerformRejectsBeforeRunningAnything(t *testing.T) {
	m := NewManager()
	cases := []struct{ name, action string }{
		{"-evil.service", "restart"},
		{"nginx.service", "mask"},
		{"nginx.service", "--now"},
		{"../x.service", "start"},
	}
	for _, c := range cases {
		_, err := m.Perform(c.name, c.action)
		e, ok := err.(*Error)
		if !ok || e.Kind != KindInvalid {
			t.Errorf("Perform(%q, %q) = %v, want an invalid-input error", c.name, c.action, err)
		}
	}
}
