# NixOS module: tuios system-wide, with the daemon and tuios-web as user
# services every user gets (systemd.user.services). A user whose daemon
# should start at boot enables lingering (users.users.NAME.linger = true).
# Usage: imports = [ tuios.nixosModules.default ];
{ self }:
{
  config,
  lib,
  ...
}:
let
  cfg = config.programs.tuios;
  daemon = config.services.tuios.daemon;
  web = config.services.tuios.web;
  units = import ./units.nix { inherit lib; };
  package = cfg.finalPackage;
in
{
  imports = [ (import ./options.nix { inherit self; }) ];

  config = lib.mkIf cfg.enable (
    lib.mkMerge [
      { environment.systemPackages = [ package ]; }

      (lib.mkIf daemon.enable {
        systemd.user.services.${units.daemonName daemon.server} = {
          description = "TUIOS daemon";
          wantedBy = [ "default.target" ];
          serviceConfig = units.daemonServiceDirectives // {
            ExecStart = lib.escapeShellArgs (units.daemonCommand { inherit package daemon; });
          };
        };
      })

      (lib.mkIf web.enable {
        systemd.user.services.tuios-web = {
          description = "TUIOS web terminal";
          wantedBy = [ "default.target" ];
          after = lib.optional daemon.enable "${units.daemonName daemon.server}.service";
          serviceConfig = units.webServiceDirectives // {
            ExecStart = lib.escapeShellArgs (units.webCommand { inherit package web; });
          };
        };
      })
    ]
  );
}
