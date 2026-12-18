package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gaurav-Gosain/tuios/internal/sockpath"
)

// TestUnitIsPure: Unit renders from the spec alone, so a Nix build can make
// the unit install-service writes. It asks no service manager, carries the
// daemon arguments after --service, keeps a %t socket for the client to
// expand, and refuses a binary that is not absolute.
//
// Negative controls: Unit calling Render asks systemctl; dropping Args from
// LoginCommand loses --server.
func TestUnitIsPure(t *testing.T) {
	logPath := stubSystemctl(t)
	text, err := Unit(Spec{
		Name: "tuios-daemon-x", Binary: "/nix/store/abc-tuios/bin/tuios",
		Socket: "%t/tuios/x.sock", Args: []string{"--server", "x"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		socketMarker + "%t/tuios/x.sock\n",
		binaryMarker + "/nix/store/abc-tuios/bin/tuios\n",
		`daemon --service '--server' 'x'`,
		"KillMode=process",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("unit lacks %q:\n%s", want, text)
		}
	}
	if got := calls(t, logPath); got != "" {
		t.Errorf("Unit called systemctl: %q", got)
	}
	if _, err := Unit(Spec{Name: "x", Binary: "tuios"}); err == nil {
		t.Error("Unit accepted a relative binary")
	}
}

// TestReadMarkersExpandsSpecifiers: a unit Nix generates names its socket
// with %t or %h, as systemd would expand them, and Serves compares the
// expanded path with the client's socket.
//
// Negative control: readMarkers without expandMarker returns "%t/...".
func TestReadMarkersExpandsSpecifiers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "u.service")
	body := socketMarker + "%t/tuios/tuios.sock\n" + binaryMarker + "/nix/store/abc/bin/tuios\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	sock, bin := readMarkers(path)
	if want := filepath.Join(sockpath.RuntimeDir(), "tuios", "tuios.sock"); sock != want {
		t.Errorf("socket = %q, want %q", sock, want)
	}
	if bin != "/nix/store/abc/bin/tuios" {
		t.Errorf("binary = %q", bin)
	}
	for in, want := range map[string]string{
		"%h/s":      passwdHome() + "/s",
		"100%%/s":   "100%/s",
		"%x":        "%x",
		"trailing%": "trailing%",
	} {
		if got := expandMarker(in); got != want {
			t.Errorf("expandMarker(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestFindUnitSearchesTheUserUnitPath: a unit a NixOS or Home Manager module
// installs lives in a folder of systemd's user unit path, not where
// install-service writes. findUnit finds it, the person's own folder wins on
// the same name, and Uninstall leaves the system one alone.
//
// Negative control: findUnit over unitDirs alone misses the system unit.
func TestFindUnitSearchesTheUserUnitPath(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CONFIG_DIRS", filepath.Join(root, "sys"))
	t.Setenv("XDG_DATA_DIRS", "")
	sysUnit := filepath.Join(root, "sys", "systemd", "user", "tuios-daemon-unittest.service")
	if err := os.MkdirAll(filepath.Dir(sysUnit), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sysUnit, []byte("[Unit]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := findUnit("tuios-daemon-unittest"); got != sysUnit {
		t.Errorf("findUnit = %q, want the system unit %q", got, sysUnit)
	}
	if ownUnit(sysUnit) {
		t.Error("a system unit reads as one tuios wrote")
	}
	stubSystemctl(t)
	if err := Uninstall("tuios-daemon-unittest"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sysUnit); err != nil {
		t.Errorf("Uninstall removed the system unit: %v", err)
	}
	own := filepath.Join(home, ".config", "systemd", "user", "tuios-daemon-unittest.service")
	if err := os.MkdirAll(filepath.Dir(own), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(own, []byte("[Unit]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := findUnit("tuios-daemon-unittest"); got != own {
		t.Errorf("findUnit = %q, want the person's own %q", got, own)
	}
}
