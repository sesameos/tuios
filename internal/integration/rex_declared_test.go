package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func declaredRexEnv(t *testing.T, lua string) Env {
	t.Helper()
	env := renderEnv(t)
	env.RexLua = func() string { return lua }
	return env
}

func rexActionsListed(args ...string) (string, error) {
	if len(args) > 0 && args[0] == "actions" {
		return "tuios_check  tuios: Check the Rex Integration\n", nil
	}
	return `{"tuios":"/nix/store/x/bin/tuios","version":"tuios version 0.13.3","lua_version":16}`, nil
}

// TestDeclaredRexLuaIsJudgedWhereItIs: with [rex] lua naming a store-placed
// tuios.lua that a layered Rex config loads, status judges that file, not one
// beside Rex's init.lua, and reports the line as declared, with Rex's listing
// of the actions as the proof. Nothing is written into Rex's folder.
func TestDeclaredRexLuaIsJudgedWhereItIs(t *testing.T) {
	store := filepath.Join(t.TempDir(), "share", "tuios", "rex", "tuios.lua")
	if err := os.MkdirAll(filepath.Dir(store), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store, RexLua(), 0o444); err != nil {
		t.Fatal(err)
	}
	env := declaredRexEnv(t, store)
	st, err := RexStatusOf(env, rexActionsListed)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Declared || st.Lua != store || st.LuaState != "current" || st.Line != "declared" || !st.Loaded || st.Check == nil {
		t.Fatalf("status of a declared tuios.lua = %+v; want the declared file judged current, the line declared and the actions loaded", st)
	}
	if _, err := os.Stat(filepath.Dir(RexConfigPath(env))); !os.IsNotExist(err) {
		t.Fatalf("status made Rex's config folder (%v)", err)
	}

	if err := os.Chmod(store, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store, append(RexLua(), []byte("-- another build\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if st, err := RexStatusOf(env, rexActionsListed); err != nil || st.LuaState == "current" {
		t.Fatalf("a declared tuios.lua that is not this build's read as %q, %v; want it not current", st.LuaState, err)
	}
}

// TestInstallLeavesADeclaredRexAlone: with [rex] lua set, install and
// uninstall refuse with the reason and write nothing into Rex's folder, so a
// layered configuration's loading of tuios is never doubled by a require line
// in the account's init.lua.
func TestInstallLeavesADeclaredRexAlone(t *testing.T) {
	env := declaredRexEnv(t, "/nix/store/0000-tuios/share/tuios/rex/tuios.lua")
	for name, run := range map[string]func() (RexResult, error){
		"install":   func() (RexResult, error) { return RexInstall(env, rexActionsListed, true, false) },
		"uninstall": func() (RexResult, error) { return RexUninstall(env, rexActionsListed) },
	} {
		if _, err := run(); err == nil || !strings.Contains(err.Error(), "[rex] lua") {
			t.Errorf("%s with [rex] lua set = %v; want a refusal naming [rex] lua", name, err)
		}
	}
	if _, err := os.Stat(filepath.Dir(RexConfigPath(env))); !os.IsNotExist(err) {
		t.Fatalf("install or uninstall wrote into Rex's config folder (%v)", err)
	}

	rel := declaredRexEnv(t, "share/tuios/rex/tuios.lua")
	if _, err := RexStatusOf(rel, rexActionsListed); err == nil {
		t.Fatal("status accepted a relative [rex] lua")
	}
}
