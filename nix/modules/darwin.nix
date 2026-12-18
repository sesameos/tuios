# nix-darwin module: tuios system-wide, with the daemon and tuios-web as
# launchd user agents.
# Usage: imports = [ tuios.darwinModules.default ];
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
        launchd.user.agents.${units.daemonName daemon.server}.serviceConfig = {
          ProgramArguments = units.daemonCommand { inherit package daemon; };
          RunAtLoad = true;
          KeepAlive.SuccessfulExit = false;
          ProcessType = "Interactive";
        };
      })

      (lib.mkIf web.enable {
        launchd.user.agents.tuios-web.serviceConfig = {
          ProgramArguments = units.webCommand { inherit package web; };
          RunAtLoad = true;
          KeepAlive.SuccessfulExit = false;
        };
      })
    ]
  );
}
