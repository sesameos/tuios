package hostsync

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestProbeFindsAUnitWhereSystemdLooks: the service probe asks systemd for
// its user unit search path (systemd-analyze --user unit-paths, which needs
// no user bus, so it works over ssh), so a daemon unit a NixOS module put in
// a system folder such as /etc/systemd/user reads as installed, as one in
// ~/.config/systemd/user does.
//
// Negative control: the probe that tested ~/.config/systemd/user alone
// reports svc=none for the system folder.
func TestProbeFindsAUnitWhereSystemdLooks(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the systemd probe runs on Linux")
	}
	root := t.TempDir()
	home := filepath.Join(root, "home")
	system := filepath.Join(root, "etc", "systemd", "user")
	bin := filepath.Join(root, "bin")
	for _, d := range []string{home, system, bin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(system, "tuios-daemon.service"), []byte("[Service]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stubs := map[string]string{
		"systemctl":       "#!/bin/sh\nexit 0\n",
		"systemd-analyze": "#!/bin/sh\n[ \"$1 $2\" = \"--user unit-paths\" ] || exit 2\necho \"" + filepath.Join(home, ".config", "systemd", "user") + "\"\necho \"" + system + "\"\n",
	}
	for name, body := range stubs {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, stderr, err := LocalRunner{}.Run(context.Background(), ProbeScript(), []string{"-"}, nil)
	if err != nil {
		t.Fatalf("probe: %v: %s", err, stderr)
	}
	if got := ParseFacts(out).Get("svc"); got != "installed" {
		t.Fatalf("svc = %q for a unit in %s; want installed\n%s", got, system, out)
	}
}
