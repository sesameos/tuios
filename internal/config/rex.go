package config

// RexConfig is the [rex] section. The daemon reads it: with Bridge on, it
// holds a control connection to a Rex server and keeps the Rex blocks that
// show tuios panes in step with the panes.
type RexConfig struct {
	// Bridge turns the Rex bridge on (default: false).
	Bridge bool `toml:"bridge"`
	// Server is the Rex server the bridge talks to: "local" or empty for
	// this machine's server, unix:///path, http://host:port or host[:port].
	Server string `toml:"server"`
	// List keeps the sessions and blocks of the Rex servers for list-rex
	// (default: true). Nil reads as on.
	List *bool `toml:"list"`
	// Servers are more Rex servers to list, as targets: a tailnet host,
	// host:port, http://host:port or unix:///path. This machine's server and
	// the hosts in its own host list are listed without it.
	Servers []string `toml:"servers"`
	// Lua is the tuios.lua a configuration loads into Rex itself, as an
	// absolute path such as a Nix store path. integration status judges that
	// file, and install and uninstall leave Rex's own files alone. Empty means
	// integration install rex places the file beside Rex's init.lua.
	Lua string `toml:"lua"`
}

// ListOn reports whether the daemon lists the Rex servers' sessions.
func (r RexConfig) ListOn() bool { return r.List == nil || *r.List }
