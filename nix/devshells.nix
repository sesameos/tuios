{ inputs, lib, ... }:
{
  imports = [ inputs.devshell.flakeModule ];
  perSystem =
    {
      config,
      pkgs,
      inputs',
      ...
    }:
    {
      devshells.default = {
        devshell = {
          name = "Golang devshell";
          meta.description = "Golang development environment";
          packages =
            builtins.attrValues {
              # The go line in go.mod. The default go in nixpkgs is
              # still 1.26.
              go = pkgs.go_1_27;
              inherit (pkgs)
                gomodifytags
                gopls
                gore
                gosec
                gotests
                gotools
                go-tools
                golangci-lint
                # The hook socket tool the integration tests pin and probe.
                socat
                # internal/gitstate and the jj tests run jj; without it they skip.
                jujutsu
                ;
            }
            ++ [
              inputs'.nix-fast-build.packages.default
              config.treefmt.build.wrapper
            ]
            ++ lib.attrValues config.treefmt.build.programs;

          # Installs the pre-commit hooks of nix/checks.nix (gofmt, treefmt)
          # when the shell is entered in a tuios clone (direnv, .envrc), so a
          # commit runs the formatters checks.treefmt and checks.pre-commit
          # enforce. The installer acts on the repository of the working
          # directory, so a shell entered from another repository with
          # nix develop <path to tuios> installs nothing there.
          startup.git-hooks.text = ''
            if [ -f "$(${lib.getExe pkgs.git} rev-parse --show-toplevel 2>/dev/null)/tuios.nix" ]; then
              ${config.pre-commit.installationScript}
            fi
          '';
        };

        commands = [
          {
            help = "Check golang vulnerabilities";
            name = "go-checksec";
            command = "gosec ./...";
          }
          {
            help = "Update go dependencies";
            name = "go-update";
            command = "go get -u ./... && go mod tidy && go mod vendor";
          }
          {
            help = "golang linter";
            package = "golangci-lint";
            category = "linters";
          }
        ];
      };
    };
}
