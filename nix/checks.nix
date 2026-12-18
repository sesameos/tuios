{ inputs, ... }:
{
  imports = [ inputs.git-hooks-nix.flakeModule ];
  perSystem =
    {
      config,
      pkgs,
      self',
      lib,
      ...
    }:
    {
      checks = {
        reuse = pkgs.runCommandLocal "reuse-lint" { buildInputs = [ pkgs.reuse ]; } ''
          cd ${../.}
          reuse lint
          touch $out
        '';
      }
      // (lib.mapAttrs' (n: lib.nameValuePair "package-${n}") self'.packages);

      # The hooks that need no module graph. go vet, go test and golangci-lint
      # run as checks.go-test and checks.go-lint (nix/gate.nix), the way the
      # justfile and CI run them.
      pre-commit = {
        settings = {
          hooks = {
            gofmt.enable = true;
            treefmt = {
              enable = true;
              package = config.treefmt.build.wrapper;
            };
          };
        };

      };
    };
}
