# Checks of what a consumer gets: the package runs, settings reach tuios
# through the layered config, and the NixOS module runs the daemon as a user
# service that a client reaches.
{ self, ... }:
{
  perSystem =
    {
      pkgs,
      lib,
      self',
      ...
    }:
    let
      tuiosLib = import ./lib.nix;
      configured = tuiosLib.configure {
        inherit pkgs;
        package = self'.packages.tuios;
        settings.appearance.scrollback_lines = 4242;
      };
    in
    {
      checks = {
        # The package version carries the tag's v (v0.13.3); the binary is
        # stamped without it (ldflags in tuios.nix), as release archives are.
        version =
          pkgs.runCommand "tuios-version" { nativeBuildInputs = [ pkgs.writableTmpDirAsHomeHook ]; }
            ''
              ${lib.getExe self'.packages.tuios} --version > version
              cat version
              grep -F 'tuios version ${lib.removePrefix "v" self'.packages.tuios.version} ' version
              grep -Fx 'By: nix' version
              touch $out
            '';

        # tuios config origin names the file that sets each key: the Nix
        # settings must come from the store nix.toml, under the layering.
        settings-layered =
          pkgs.runCommand "tuios-settings-layered"
            {
              nativeBuildInputs = [
                configured
                pkgs.writableTmpDirAsHomeHook
              ];
            }
            ''
              export XDG_CONFIG_HOME="$HOME/.config" XDG_STATE_HOME="$HOME/.state"
              tuios config origin > origin
              cat origin
              grep -E '^appearance\.scrollback_lines +nix\.toml$' origin
              touch $out
            '';

        # The package ships its shell integration scripts and configure names
        # the folder: [shell] integration_dir comes from nix.toml, and the
        # store folder holds exactly what this binary writes, which is what
        # tuios checks before a pane reads it.
        shell-integration-shipped =
          pkgs.runCommand "tuios-shell-integration-shipped"
            {
              nativeBuildInputs = [
                configured
                pkgs.writableTmpDirAsHomeHook
              ];
            }
            ''
              export XDG_CONFIG_HOME="$HOME/.config" XDG_STATE_HOME="$HOME/.state"
              tuios config origin > origin
              cat origin
              grep -E '^shell\.integration_dir +nix\.toml$' origin
              shipped=${self'.packages.tuios}/${self'.packages.tuios.shellIntegrationDir}
              tuios shell-integration write "$PWD/fresh"
              diff -r "$shipped" "$PWD/fresh"
              test ! -e "$XDG_STATE_HOME/tuios/shell-integration"
              touch $out
            '';

        # The package ships Rex's tuios.lua and configure names it as [rex]
        # lua: integration status rex judges that store file as current and
        # the line as declared, and install refuses to write Rex's own files.
        rex-lua-shipped =
          pkgs.runCommand "tuios-rex-lua-shipped"
            {
              nativeBuildInputs = [
                configured
                pkgs.writableTmpDirAsHomeHook
              ];
            }
            ''
              export XDG_CONFIG_HOME="$HOME/.config" XDG_STATE_HOME="$HOME/.state"
              tuios config origin > origin
              grep -E '^rex\.lua +nix\.toml$' origin
              tuios integration status rex > status
              cat status
              grep -F 'tuios.lua: ${self'.packages.tuios}/${self'.packages.tuios.rexLua}, declared by [rex] lua.' status
              grep -F 'tuios.lua: current (version ' status
              grep -F 'init.lua: the configuration that declares [rex] lua loads it' status
              if tuios integration install rex 2> refused; then
                echo "install wrote Rex's files with [rex] lua declared" >&2
                exit 1
              fi
              cat refused
              grep -F '[rex] lua declares' refused
              test ! -e "$XDG_CONFIG_HOME/rex"
              touch $out
            '';

        # programs.tuios.settings is typed from nix/options.json: a wrong type,
        # an int out of its range and a value outside an enum fail evaluation;
        # a file-only table and a key tuios does not list still pass as TOML,
        # and an option left unset is not written to nix.toml.
        options-typed =
          let
            evalSettings =
              settings:
              (lib.evalModules {
                modules = [
                  (import ./modules/options.nix { inherit self; })
                  {
                    options.assertions = lib.mkOption {
                      type = lib.types.listOf lib.types.unspecified;
                      default = [ ];
                    };
                    config = {
                      _module.args.pkgs = pkgs;
                      programs.tuios = { inherit settings; };
                    };
                  }
                ];
              }).config.programs.tuios;
            refused =
              settings: !(builtins.tryEval (builtins.deepSeq (evalSettings settings).settings true)).success;
            good = evalSettings {
              appearance.scrollback_lines = 4242;
              shell.kind = "bash";
              hosts.box.addr = "box.example";
            };
          in
          assert refused { appearance.scrollback_lines = "many"; };
          assert refused { agents.acp_version = 9; };
          assert refused { shell.kind = "fish"; };
          pkgs.runCommand "tuios-options-typed" { } ''
            cat ${good.finalPackage.configDir}/tuios/nix.toml
            grep -Fx 'scrollback_lines = 4242' ${good.finalPackage.configDir}/tuios/nix.toml
            grep -Fx 'kind = "bash"' ${good.finalPackage.configDir}/tuios/nix.toml
            grep -Fx 'addr = "box.example"' ${good.finalPackage.configDir}/tuios/nix.toml
            if grep -F 'acp_version' ${good.finalPackage.configDir}/tuios/nix.toml; then
              echo "an unset option was written to nix.toml" >&2
              exit 1
            fi
            touch $out
          '';

        # A plugin folder given to configure is placed in the store
        # configuration folder, enabled, and approved by that configuration:
        # pr-status runs programs and asks for the ui grant, so anywhere else
        # it would wait for an answer. approve and uninstall refuse it.
        plugin-declared =
          let
            withPlugin = tuiosLib.configure {
              inherit pkgs;
              package = self'.packages.tuios;
              plugins."tuios.pr-status" = "${self}/plugins/pr-status";
            };
          in
          pkgs.runCommand "tuios-plugin-declared"
            {
              nativeBuildInputs = [
                withPlugin
                pkgs.jq
                pkgs.writableTmpDirAsHomeHook
              ];
            }
            ''
              export XDG_CONFIG_HOME="$HOME/.config" XDG_STATE_HOME="$HOME/.state"
              tuios plugins list --json > list.json
              cat list.json
              jq -e '.[] | select(.plugin_id == "tuios.pr-status")
                | .origin == "shared" and .enabled and .error == null
                  and .plugin.approval == "declared" and .plugin.held_grants == ["ui"]' list.json
              for verb in "approve tuios.pr-status --yes" "uninstall tuios.pr-status --yes"; do
                if tuios plugins $verb 2> refused; then
                  echo "tuios plugins $verb changed a declared plugin" >&2
                  exit 1
                fi
                cat refused
                grep -F 'Nix configuration provides' refused
              done
              test ! -e "$XDG_STATE_HOME/tuios/plugins"
              touch $out
            '';

        # The wrapper names itself (TUIOS_WRAPPER), so the tmux link
        # tmux-shim makes runs the wrapper with these settings, not the bare
        # package binary, and a call through it is answered by the shim,
        # which tuios chooses by the name it was run as.
        tmux-shim-runs-the-wrapper =
          pkgs.runCommand "tuios-tmux-shim-runs-the-wrapper"
            {
              nativeBuildInputs = [
                configured
                pkgs.writableTmpDirAsHomeHook
              ];
            }
            ''
              export XDG_CONFIG_HOME="$HOME/.config" XDG_STATE_HOME="$HOME/.state" XDG_RUNTIME_DIR="$HOME/rt"
              mkdir -m 700 "$XDG_RUNTIME_DIR"
              export TUIOS_SESSION=check TUIOS_PANE_ID=0123456789abcdef
              tuios tmux-shim -- sh -c 'readlink "$(command -v tmux)"; tmux -V' > shim
              cat shim
              grep -Fx '${configured}/bin/tuios' shim
              grep -E '^tmux ' shim
              touch $out
            '';

        # configure renders the Omarchy plugin with the wrapper itself: linked
        # where Omarchy loads plugins, as Home Manager links it, status judges
        # it declared and current, running the wrapper, and install and
        # uninstall refuse and leave the link and the menu file alone.
        omarchy-plugin-shipped =
          pkgs.runCommand "tuios-omarchy-plugin-shipped"
            {
              nativeBuildInputs = [
                configured
                pkgs.writableTmpDirAsHomeHook
              ];
            }
            ''
              export XDG_CONFIG_HOME="$HOME/.config" XDG_STATE_HOME="$HOME/.state"
              plugin=${configured}/${configured.omarchyPlugin}
              test -x "$plugin/tuios-menu"
              grep -Fx 'tuios=${configured}/bin/tuios' "$plugin/tuios-menu"
              mkdir -p "$HOME/.config/omarchy/plugins"
              ln -s "$plugin" "$HOME/.config/omarchy/plugins/tuios.agents"
              tuios integration status omarchy > status
              cat status
              grep -F "Bar widget: declared, $HOME/.config/omarchy/plugins/tuios.agents is $plugin, which runs ${configured}/bin/tuios. It is the plugin this tuios renders for that folder." status
              for verb in install uninstall; do
                if tuios integration $verb omarchy > said 2> refused; then
                  echo "$verb changed a declared Omarchy plugin" >&2
                  exit 1
                fi
                cat said refused
                grep -F 'a folder tuios cannot write' refused
                if [ -s said ]; then
                  echo "$verb said more than its refusal" >&2
                  exit 1
                fi
              done
              test "$(readlink "$HOME/.config/omarchy/plugins/tuios.agents")" = "$plugin"
              test ! -e "$HOME/.config/omarchy/extensions"
              touch $out
            '';
      }
      // lib.optionalAttrs pkgs.stdenv.hostPlatform.isLinux {
        nixos-module = pkgs.testers.runNixOSTest {
          name = "tuios-nixos-module";
          nodes.machine = {
            imports = [ self.nixosModules.default ];
            programs.tuios = {
              enable = true;
              package = self'.packages.tuios;
              settings.startup.daemon = true;
            };
            services.tuios.daemon.enable = true;
            users.users.alice = {
              isNormalUser = true;
              linger = true;
            };
          };
          # A client starts a daemon of its own when none answers, so a client
          # that works proves nothing about the unit. The unit's main process
          # must be up past its restart window before any client runs, stay
          # the same process, and be the only tuios daemon of the user.
          testScript = ''
            def unit_pid():
                status, out = machine.systemctl("show -p MainPID --value tuios-daemon.service", "alice")
                assert status == 0, out
                return out.strip()

            def daemons():
                return machine.succeed("pgrep -u alice -f 'tuios.* daemon' | wc -l").strip()

            machine.wait_for_unit("multi-user.target")
            machine.wait_for_unit("tuios-daemon.service", "alice")
            machine.sleep(5)
            status, state = machine.systemctl("is-active tuios-daemon.service", "alice")
            assert state.strip() == "active", f"tuios-daemon.service is {state.strip()}"
            pid = unit_pid()
            assert pid != "0", "tuios-daemon.service has no main process"
            cmdline = machine.succeed(f"tr '\\0' ' ' </proc/{pid}/cmdline")
            assert "daemon --service" in cmdline, cmdline
            assert daemons() == "1", "a tuios daemon runs beside the unit before any client"

            machine.succeed("su - alice -c 'tuios new probe --detach'")
            machine.succeed("su - alice -c 'tuios ls' | grep -F probe")
            assert unit_pid() == pid, "the unit's daemon was replaced"
            assert daemons() == "1", "a client started a daemon of its own beside the unit"

            # The pane's shell reads its prompt marks from the package's store
            # folder ([shell] integration_dir from the module's nix.toml), and
            # the daemon writes nothing under the user's state folder.
            machine.wait_until_succeeds(
                "pgrep -u alice -a bash | grep -F -- '--rcfile ${self'.packages.tuios}/${self'.packages.tuios.shellIntegrationDir}/bash/tuios.bash'",
                timeout=60,
            )
            machine.fail("test -e /home/alice/.local/state/tuios/shell-integration")
          '';
        };
      };
    };
}
