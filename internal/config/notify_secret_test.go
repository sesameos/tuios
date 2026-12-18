package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestSecretComesFromOneSource: a notify secret set in two places is an
// error naming the key and its three forms, at send time and in validation,
// never a quiet pick of the first; the ntfy topic, which is the secret on a
// public server, reads from url_file as a token does, so a configuration in
// a readable place (a Nix store) need not hold it, and a file others can
// read is refused.
//
// Negative controls: with the first source taken, the two-source case
// resolves; with the validator warning, Errors stays empty; with url read
// only from url, TopicURL is empty.
func TestSecretComesFromOneSource(t *testing.T) {
	dir := t.TempDir()
	topic := filepath.Join(dir, "topic")
	if err := os.WriteFile(topic, []byte("https://ntfy.sh/a-long-random-topic\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := ResolveSecret("ntfy.token", "inline", "", topic); err == nil || !strings.Contains(err.Error(), "ntfy.token, ntfy.token_env and ntfy.token_file") {
		t.Fatalf("two sources = %v; want an error naming ntfy.token and its forms", err)
	}

	got, err := NtfyConfig{URLFile: topic}.TopicURL()
	if err != nil || got != "https://ntfy.sh/a-long-random-topic" {
		t.Fatalf("TopicURL from url_file = %q, %v", got, err)
	}

	if runtime.GOOS != "windows" {
		open := filepath.Join(dir, "open")
		if err := os.WriteFile(open, []byte("https://ntfy.sh/x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := (NtfyConfig{URLFile: open}).TopicURL(); err == nil {
			t.Fatal("a topic file other users can read was accepted")
		}
	}

	cfg := DefaultConfig()
	cfg.Notify.Ntfy = &NtfyConfig{URL: "https://ntfy.sh/x", URLFile: topic}
	var result ValidationResult
	validateNotify(cfg, &result)
	found := false
	for _, e := range result.Errors {
		if e.Key == "ntfy.url" {
			found = true
		}
	}
	if !found {
		t.Fatalf("validation of url and url_file both set = %+v; want an error for ntfy.url", result)
	}
}
