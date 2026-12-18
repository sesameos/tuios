package config

import "testing"

// TestHookSocketValues: [agents] hook_socket takes auto, none, nc, socat and
// an absolute path whose file name is nc or socat, and refuses anything else
// at set time. A refused value, and empty, read as auto.
func TestHookSocketValues(t *testing.T) {
	for v, want := range map[string]string{
		"":                             HookSocketAuto,
		"auto":                         HookSocketAuto,
		" None ":                       HookSocketNone,
		"NC":                           HookSocketNC,
		"socat":                        HookSocketSocat,
		"/usr/bin/nc":                  "/usr/bin/nc",
		"/nix/store/x-socat/bin/socat": "/nix/store/x-socat/bin/socat",
		"bin/socat":                    HookSocketAuto,
		"ncat":                         HookSocketAuto,
		"/usr/bin/curl":                HookSocketAuto,
	} {
		if got := NormalizeHookSocket(v); got != want {
			t.Errorf("NormalizeHookSocket(%q) = %q, want %q", v, got, want)
		}
		refused := CheckHookSocket(v) != nil
		if wantRefused := want == HookSocketAuto && v != "" && v != "auto"; refused != wantRefused {
			t.Errorf("CheckHookSocket(%q) refused %v, want %v", v, refused, wantRefused)
		}
	}
}

// TestHookSocketIsRegisteredAsReachingTheHost: the option is in the registry
// with auto as its default and its check, and a look cannot set it, since its
// value names a program the host runs.
func TestHookSocketIsRegisteredAsReachingTheHost(t *testing.T) {
	o, ok := LookupOption("agents.hook_socket")
	if !ok {
		t.Fatal("agents.hook_socket is not in the option registry")
	}
	if o.Default != HookSocketAuto {
		t.Errorf("agents.hook_socket defaults to %q, want %q", o.Default, HookSocketAuto)
	}
	if o.Check == nil || o.Check("ncat") == nil {
		t.Error("agents.hook_socket takes ncat")
	}
	if !ReachesHost("agents.hook_socket") || IsLookKey("agents.hook_socket") {
		t.Error("a look may set agents.hook_socket")
	}
}
