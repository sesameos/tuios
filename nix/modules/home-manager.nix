# Home Manager module: tuios for one user, with the daemon and tuios-web as
# user services (systemd on Linux, launchd on macOS).
# Usage: imports = [ tuios.homeModules.default ];
{ self }:
{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.programs.tuios;
  daemon = config.services.tuios.daemon;
  web = config.services.tuios.web;
  units = import ./units.nix { inherit lib; };
  package = cfg.finalPackage;
  isLinux = pkgs.stdenv.hostPlatform.isLinux;
  isDarwin = pkgs.stdenv.hostPlatform.isDarwin;
  daemonArgv = units.daemonCommand { inherit package daemon; };
  webArgv = units.webCommand { inherit package web; };
in
{
  imports = [ (import ./options.nix { inherit self; }) ];

  config = lib.mkIf cfg.enable (
    lib.mkMerge [
      { home.packages = [ package ]; }

      (lib.mkIf (daemon.enable && isLinux) {
        systemd.user.services.${units.daemonName daemon.server} = {
          Unit.Description = "TUIOS daemon";
          Service = units.daemonServiceDirectives // {
            ExecStart = lib.escapeShellArgs daemonArgv;
          };
          Install.WantedBy = [ "default.target" ];
        };
      })

      (lib.mkIf (daemon.enable && isDarwin) {
        launchd.agents.${units.daemonName daemon.server} = {
          enable = true;
          config = {
            ProgramArguments = daemonArgv;
            RunAtLoad = true;
            KeepAlive.SuccessfulExit = false;
            ProcessType = "Interactive";
          };
        };
      })

      (lib.mkIf (web.enable && isLinux) {
        systemd.user.services.tuios-web = {
          Unit = {
            Description = "TUIOS web terminal";
            After = lib.optional daemon.enable "${units.daemonName daemon.server}.service";
          };
          Service = units.webServiceDirectives // {
            ExecStart = lib.escapeShellArgs webArgv;
          };
          Install.WantedBy = [ "default.target" ];
        };
      })

      (lib.mkIf (web.enable && isDarwin) {
        launchd.agents.tuios-web = {
          enable = true;
          config = {
            ProgramArguments = webArgv;
            RunAtLoad = true;
            KeepAlive.SuccessfulExit = false;
          };
        };
      })
    ]
  );
}
