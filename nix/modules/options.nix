# The option tree every module system shares: programs.tuios and
# services.tuios.{daemon,web}. Each module imports this and maps the options
# onto its own primitives (home.packages, environment.systemPackages,
# systemd.user.services, launchd agents).
{ self }:
{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.programs.tuios;
  toml = pkgs.formats.toml { };
  tuiosLib = import ../lib.nix;

  # nix/options.json is written from tuios's option registry and held to it
  # by TestNixOptionsMatchRegistry, so every option tuios list-options shows
  # is declared here with its type: a string with accepted values is an enum,
  # an int with a range is bounded. Each table also takes keys it does not
  # declare (the file-only keys and tables such as [hosts.NAME]), as TOML. An
  # option left unset is not written to nix.toml, so tuios's own default
  # applies.
  registry = lib.importJSON ../options.json;
  typeOf =
    o:
    if o.type == "bool" then
      lib.types.bool
    else if o.type == "int" then
      (
        if o ? range then
          lib.types.ints.between (builtins.elemAt o.range 0) (builtins.elemAt o.range 1)
        else
          lib.types.int
      )
    else if o ? accepted then
      lib.types.enum o.accepted
    else
      lib.types.str;
  leaves = builtins.foldl' (
    acc: o:
    lib.recursiveUpdate acc (
      lib.setAttrByPath (lib.splitString "." o.path) {
        _leaf = lib.mkOption {
          type = lib.types.nullOr (typeOf o);
          default = null;
          inherit (o) description;
        };
      }
    )
  ) { } registry;
  declare = lib.mapAttrs (
    _: v:
    v._leaf or (lib.mkOption {
      type = table v;
      default = { };
    })
  );
  table =
    tree:
    lib.types.submodule {
      freeformType = toml.type;
      options = declare tree;
    };
  prune =
    v:
    if builtins.isAttrs v then
      lib.filterAttrs (_: x: x != null && x != { }) (lib.mapAttrs (_: prune) v)
    else
      v;
in
{
  options.programs.tuios = {
    enable = lib.mkEnableOption "tuios, the terminal UI operating system";

    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.tuios;
      defaultText = lib.literalExpression "tuios.packages.\${system}.tuios";
      description = "The tuios package. It provides tuios and tuios-web.";
    };

    settings = lib.mkOption {
      type = table leaves;
      default = { };
      example = lib.literalExpression ''
        {
          appearance.theme = "catppuccin_frappe";
          startup = { daemon = true; tiled = true; session = "main"; };
          keybindings.preset = "tmux";
        }
      '';
      description = ''
        tuios configuration, rendered to TOML. Every option `tuios
        list-options` lists is declared with its type (from nix/options.json,
        generated from tuios's option registry); keys set in the file only
        are taken as TOML. The file is read-only in the store and is
        layered under `~/.config/tuios/local.toml`, which tuios writes when
        it exists, and under a user-owned `~/.config/tuios/config.toml`,
        which replaces it.
      '';
    };

    plugins = lib.mkOption {
      type = lib.types.attrsOf lib.types.path;
      default = { };
      example = lib.literalExpression ''{ "tuios.pr-status" = "''${tuios.src}/plugins/pr-status"; }'';
      description = ''
        Plugin folders, each holding a tuios-plugin.toml or herdr-plugin.toml,
        by plugin id (the id in the manifest, which [plugins] enabled names). They are placed in the store configuration folder's
        plugins folder and enabled. That configuration approves a tuios
        plugin there, with the grants its manifest asks for, so it runs with
        no answer on the machine (`tuios plugins list --json` reports origin
        shared and approval declared).
      '';
    };

    finalPackage = lib.mkOption {
      type = lib.types.package;
      readOnly = true;
      default = tuiosLib.configure {
        inherit pkgs;
        inherit (cfg) package plugins;
        settings = prune cfg.settings;
      };
      defaultText = lib.literalExpression "package wrapped with settings";
      description = "The tuios package with the settings applied. Install this one.";
    };
  };

  options.services.tuios = {
    daemon = {
      enable = lib.mkEnableOption ''
        the tuios daemon as a user service, so sessions start at login (at
        boot with lingering on Linux) and survive the terminal that started
        them. The unit carries the directives tuios daemon install-service
        writes'';

      server = lib.mkOption {
        type = lib.types.nullOr lib.types.str;
        default = null;
        description = ''
          A named daemon (`--server NAME`), with its own socket and saved
          sessions. null is the default daemon.
        '';
      };

      loginShell = lib.mkOption {
        type = lib.types.path;
        default = "${pkgs.bashInteractive}/bin/bash";
        defaultText = lib.literalExpression ''"''${pkgs.bashInteractive}/bin/bash"'';
        description = ''
          The shell the daemon starts through, as a login shell, so panes get
          the PATH a login gives and not the service manager's.
        '';
      };

      extraArgs = lib.mkOption {
        type = lib.types.listOf lib.types.str;
        default = [ ];
        example = [ "--log-level=basic" ];
        description = "Extra arguments for tuios daemon.";
      };
    };

    web = {
      enable = lib.mkEnableOption "tuios-web, tuios in a web browser, as a user service";

      host = lib.mkOption {
        type = lib.types.str;
        default = "localhost";
        description = "Address tuios-web binds. A LAN address needs TLS.";
      };

      port = lib.mkOption {
        type = lib.types.port;
        default = 7681;
        description = "Port tuios-web listens on.";
      };

      passwordFile = lib.mkOption {
        type = lib.types.nullOr lib.types.str;
        default = null;
        example = "/run/secrets/tuios-web";
        description = ''
          File whose first line is the browser password. It must be owned by
          the user, mode 600 or 400. A path string, not a Nix path, so the
          secret stays out of the store. null requires `extraArgs` to name
          another authentication.
        '';
      };

      tls = lib.mkOption {
        type = lib.types.enum [
          "none"
          "auto"
          "files"
        ];
        default = "none";
        description = ''
          none serves plain HTTP (loopback only), auto serves a self-signed
          certificate tuios-web keeps, files serves `certFile` and `keyFile`.
        '';
      };

      certFile = lib.mkOption {
        type = lib.types.nullOr lib.types.str;
        default = null;
        description = "PEM certificate for tls = files.";
      };

      keyFile = lib.mkOption {
        type = lib.types.nullOr lib.types.str;
        default = null;
        description = "PEM private key for tls = files.";
      };

      defaultSession = lib.mkOption {
        type = lib.types.nullOr lib.types.str;
        default = null;
        description = "Session every browser attaches to.";
      };

      extraArgs = lib.mkOption {
        type = lib.types.listOf lib.types.str;
        default = [ ];
        example = [ "--read-only" ];
        description = "Extra arguments for tuios-web.";
      };
    };
  };

  config.assertions = [
    {
      assertion = !config.services.tuios.daemon.enable || cfg.enable;
      message = "services.tuios.daemon.enable needs programs.tuios.enable.";
    }
    {
      assertion = !config.services.tuios.web.enable || cfg.enable;
      message = "services.tuios.web.enable needs programs.tuios.enable.";
    }
    {
      assertion =
        let
          w = config.services.tuios.web;
        in
        !w.enable || w.tls != "files" || (w.certFile != null && w.keyFile != null);
      message = "services.tuios.web.tls = \"files\" needs certFile and keyFile.";
    }
  ];
}
