# Builders shared by the overlay and the modules.
#
# configure wraps a tuios package with a settings file. tuios has no --config
# flag: it resolves tuios/config.toml through XDG_CONFIG_HOME, then
# XDG_CONFIG_DIRS (internal/config/userconfig.go, GetConfigPath). The wrapper
# prefixes XDG_CONFIG_DIRS with a store directory whose tuios/config.toml
# includes, in order:
#   1. nix.toml                       the settings given here, read-only
#   2. ?~/.config/tuios/local.toml    optional and writable, wins over 1
# A user-owned ~/.config/tuios/config.toml takes precedence over the whole
# store config, so a person who writes their own file keeps full control.
# Settings-page and set-config writes go to local.toml when it exists.
{
  configure =
    {
      pkgs,
      package,
      settings ? { },
    }:
    if settings == { } then
      package
    else
      let
        toml = pkgs.formats.toml { };
        configDir = pkgs.linkFarm "tuios-config" [
          {
            name = "tuios/nix.toml";
            path = toml.generate "nix.toml" settings;
          }
          {
            name = "tuios/config.toml";
            path = toml.generate "config.toml" {
              include = [
                "nix.toml"
                "?~/.config/tuios/local.toml"
              ];
            };
          }
        ];
      in
      pkgs.symlinkJoin {
        name = "${package.name}-configured";
        paths = [ package ];
        nativeBuildInputs = [ pkgs.makeBinaryWrapper ];
        postBuild = ''
          for bin in $out/bin/*; do
            wrapProgram "$bin" --prefix XDG_CONFIG_DIRS : ${configDir}
          done
        '';
        passthru = (package.passthru or { }) // {
          unwrapped = package;
          inherit configDir;
        };
        meta = package.meta // {
          mainProgram = "tuios";
        };
      };
}
