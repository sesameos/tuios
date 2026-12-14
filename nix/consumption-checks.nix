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
          '';
        };
      };
    };
}
