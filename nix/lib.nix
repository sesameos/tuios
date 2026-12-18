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
#
# A package that ships its shell integration scripts and Rex's tuios.lua
# (passthru shellIntegrationDir and rexLua, tuios.nix) has [shell]
# integration_dir and [rex] lua set to those store paths under the given
# settings, so tuios reads the scripts there and status judges the tuios.lua a
# layered Rex config loads; settings that name other paths win. The Rex config
# loads it itself: dofile("<package>/<rexLua>").setup{}.
#
# The tuios wrapper names itself and the binary it runs (TUIOS_WRAPPER,
# TUIOS_WRAPPED; internal/selfbin), so what tuios writes for later use (the
# tmux shim link, service units, resume commands) runs the wrapper with these
# settings, not the bare package binary. [daemon] binary wins over it.
#
# A wrapper that can run on the build platform also carries the Omarchy bar
# widget plugin at passthru.omarchyPlugin, rendered by the wrapper itself
# (tuios integration render omarchy) so the widget and its menu run this
# configured tuios. Link it at ~/.config/omarchy/plugins/tuios.agents (Home
# Manager xdg.configFile); tuios integration status omarchy then judges it as
# declared, and install and uninstall leave it alone. The menu row in
# omarchy-menu.jsonc stays the person's own.
#
# plugins names plugin folders by plugin id, the id in each manifest. They go in the store
# configuration folder's tuios/plugins, which tuios reads as a shared plugins
# folder, and their names are added to [plugins] enabled. That configuration
# approves a tuios plugin there (herdrplugin OriginShared, ApprovalDeclared).
{
  configure =
    {
      pkgs,
      package,
      settings ? { },
      plugins ? { },
    }:
    let
      shipped =
        pkgs.lib.recursiveUpdate
          (pkgs.lib.optionalAttrs (package ? shellIntegrationDir) {
            shell.integration_dir = "${package}/${package.shellIntegrationDir}";
          })
          (
            pkgs.lib.optionalAttrs (package ? rexLua) {
              rex.lua = "${package}/${package.rexLua}";
            }
          );
      merged = pkgs.lib.recursiveUpdate (pkgs.lib.recursiveUpdate shipped settings) (
        pkgs.lib.optionalAttrs (plugins != { }) {
          plugins.enabled = pkgs.lib.unique ((settings.plugins.enabled or [ ]) ++ builtins.attrNames plugins);
        }
      );
      canRun = pkgs.stdenv.buildPlatform.canExecute pkgs.stdenv.hostPlatform;
      omarchyPlugin = "share/tuios/omarchy/tuios.agents";
    in
    if merged == { } then
      package
    else
      let
        toml = pkgs.formats.toml { };
        configDir = pkgs.linkFarm "tuios-config" (
          pkgs.lib.mapAttrsToList (name: path: {
            name = "tuios/plugins/${name}";
            inherit path;
          }) plugins
          ++ [
            {
              name = "tuios/nix.toml";
              path = toml.generate "nix.toml" merged;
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
          ]
        );
      in
      pkgs.symlinkJoin {
        name = "${package.name}-configured";
        paths = [ package ];
        nativeBuildInputs = [
          pkgs.makeBinaryWrapper
          pkgs.jq
        ];
        postBuild = ''
          for bin in $out/bin/*; do
            self=()
            if [ "$(basename "$bin")" = tuios ]; then
              self=(--set TUIOS_WRAPPER "$bin" --set TUIOS_WRAPPED ${package}/bin/tuios)
            fi
            wrapProgram "$bin" --prefix XDG_CONFIG_DIRS : ${configDir} "''${self[@]}"
          done
        ''
        + pkgs.lib.optionalString canRun ''
          plugin="$out/${omarchyPlugin}"
          mkdir -p "$plugin"
          HOME="$TMPDIR" "$out/bin/tuios" integration render omarchy \
            --command "$out/bin/tuios" --plugin-dir "$plugin" > "$TMPDIR/omarchy.json"
          for name in $(jq -r '.files[] | select(.anchor == "omarchy-plugin") | .path' "$TMPDIR/omarchy.json"); do
            jq -j --arg name "$name" '.files[] | select(.anchor == "omarchy-plugin" and .path == $name) | .content' \
              "$TMPDIR/omarchy.json" > "$plugin/$name"
            if [ "$(jq --arg name "$name" '.files[] | select(.anchor == "omarchy-plugin" and .path == $name) | .executable' "$TMPDIR/omarchy.json")" = true ]; then
              chmod +x "$plugin/$name"
            fi
          done
          test -s "$plugin/manifest.json"
        '';
        passthru =
          (package.passthru or { })
          // {
            unwrapped = package;
            inherit configDir;
          }
          // pkgs.lib.optionalAttrs canRun { inherit omarchyPlugin; };
        meta = package.meta // {
          mainProgram = "tuios";
        };
      };
}
