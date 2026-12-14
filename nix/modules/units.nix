# The daemon and web commands and the systemd unit bodies, shared by the
# home-manager and NixOS modules so both run the same unit.
#
# The daemon unit mirrors internal/service/systemd_linux.go unit(): the
# command runs through the login shell, DISPLAY, WAYLAND_DISPLAY and
# XAUTHORITY are unset so [daemon] display = "follow" gives each session the
# display of the client that attached last, KillMode=process lets programs
# a pane started on purpose outlive the daemon, OOMPolicy=continue keeps one
# pane's OOM kill from stopping the unit, and Restart=on-failure leaves a
# daemon stopped by kill-server (exit 0) stopped.
{ lib }:
{
  daemonName = server: if server == null then "tuios-daemon" else "tuios-daemon-${server}";

  daemonCommand =
    { package, daemon }:
    let
      args = [
        (lib.getExe package)
      ]
      ++ lib.optionals (daemon.server != null) [
        "--server"
        daemon.server
      ]
      ++ [
        "daemon"
        "--service"
      ]
      ++ daemon.extraArgs;
    in
    [
      daemon.loginShell
      "-l"
      "-c"
      "exec ${lib.escapeShellArgs args}"
    ];

  webCommand =
    { package, web }:
    [
      (lib.getExe' package "tuios-web")
      "--host"
      web.host
      "--port"
      (toString web.port)
    ]
    ++ lib.optionals (web.passwordFile != null) [
      "--password-file"
      web.passwordFile
    ]
    ++ lib.optional (web.tls == "auto") "--auto-tls"
    ++ lib.optionals (web.tls == "files") [
      "--cert"
      web.certFile
      "--key"
      web.keyFile
    ]
    ++ lib.optionals (web.defaultSession != null) [
      "--default-session"
      web.defaultSession
    ]
    ++ web.extraArgs;

  daemonServiceDirectives = {
    Type = "simple";
    UnsetEnvironment = "DISPLAY WAYLAND_DISPLAY XAUTHORITY";
    KillMode = "process";
    OOMPolicy = "continue";
    Restart = "on-failure";
    RestartSec = 2;
  };

  webServiceDirectives = {
    Type = "simple";
    Restart = "on-failure";
    RestartSec = 2;
  };
}
