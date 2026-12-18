# The Go gate as checks: the unit tests of `just test` and the linters of
# `just lint`, offline in the build sandbox. Both reuse the tuios derivation,
# so they run in the workspace it builds (package.work: go.work without
# e2e/tui and plugins/ci) with its vendored dependencies (vendorHash), on its
# Go. golangci-lint is built at the version scripts/tool-versions.env pins,
# which CI and the justfile run.
_: {
  perSystem =
    {
      pkgs,
      lib,
      self',
      ...
    }:
    let
      tuios = self'.packages.tuios;

      toolVersions = builtins.readFile ../scripts/tool-versions.env;
      pinned =
        key:
        let
          m = builtins.match ".*\n${key}=([^\n]+)\n.*" ("\n" + toolVersions + "\n");
        in
        if m == null then throw "scripts/tool-versions.env has no ${key}" else builtins.head m;

      golangci-lint = pkgs.golangci-lint.overrideAttrs (
        finalAttrs: _: {
          version = lib.removePrefix "v" (pinned "GOLANGCI_LINT_VERSION");
          src = pkgs.fetchFromGitHub {
            owner = "golangci";
            repo = "golangci-lint";
            tag = "v${finalAttrs.version}";
            hash = "sha256-HATA7JKHwEouM+8jYZbQrkX7p4gut4IpyTvcBexu/4o=";
          };
          vendorHash = "sha256-ekP/zDhYMpMG+tYAyYHNfLOCt/JkxrXUw1jHUEfsM8k=";
        }
      );

      # The Go libraries of this repository; ./... stops at a nested module.
      libraries = [
        "progstatus"
        "vt"
        "swatch"
        "shot"
        "tml"
        "plot"
        "loom"
        "sketch"
        "acp"
        "harness"
        "nitpick"
        "progresume"
        "trp"
      ];
      packages = lib.concatStringsSep " " ([ "./..." ] ++ map (d: "./${d}/...") libraries);

      platforms = lib.filter (l: l != "" && !lib.hasPrefix "#" l) (
        lib.splitString "\n" (builtins.readFile ../scripts/platforms.txt)
      );

      isolation = "'^TestTheSuiteWritesNothingOutsideItsOwnTree$'";

      gate =
        name:
        { inputs, run }:
        tuios.overrideAttrs (
          _: previous: {
            pname = "tuios-${name}";
            # The package's own vendor directory; a new pname would otherwise
            # name, and fetch, a second one.
            inherit (tuios) goModules;
            doCheck = false;
            nativeBuildInputs = previous.nativeBuildInputs ++ [ pkgs.git ] ++ inputs;
            buildPhase = ''
              runHook preBuild
              export GOCACHE="$TMPDIR/go-cache"
              ${run}
              runHook postBuild
            '';
            postInstall = "";
            installPhase = "touch $out";
          }
        );
    in
    {
      checks = {
        # `just test` with go-test.yml's isolation guard: a home that looks
        # used is seeded, the suite runs with it and its XDG folders, and the
        # guard fails when a test wrote into them. A CI runner has system
        # terminfo (guestenv.PaneTerm keeps a TERM only when its entry
        # exists) and util-linux (tests start setsid); stdenv has neither.
        # socat is the hook socket tool the integration tests pin and probe;
        # jujutsu is the jj the internal/gitstate tests run, which skip
        # without it.
        go-test = gate "go-test" {
          inputs = [
            pkgs.util-linux
            pkgs.socat
            pkgs.jujutsu
          ];
          run = ''
            home="$TMPDIR/home"
            export HOME="$home" XDG_CONFIG_HOME="$home/config" XDG_DATA_HOME="$home/data" \
              XDG_STATE_HOME="$home/state" XDG_CACHE_HOME="$home/cache" XDG_RUNTIME_DIR="$home/run"
            export TERMINFO_DIRS="${pkgs.ncurses}/share/terminfo"
            TUIOS_ISOLATION_SEED="$home" go test -count=1 -run ${isolation} ./internal/testutil/
            go test -count=1 -timeout 20m -skip ${isolation} ${packages}
            TUIOS_ISOLATION_VERIFY="$home" go test -count=1 -run ${isolation} ./internal/testutil/
          '';
        };

        # `just lint`: golangci-lint at the pinned version on the root module
        # and each library, go vet for every OS in scripts/platforms.txt, and
        # the internal/lint checks.
        go-lint = gate "go-lint" {
          inputs = [ golangci-lint ];
          run = ''
            export HOME="$TMPDIR/home" GOLANGCI_LINT_CACHE="$TMPDIR/golangci-lint-cache"
            golangci-lint run --timeout 20m --allow-serial-runners
            for dir in ${lib.concatStringsSep " " libraries}; do
              (cd "$dir" && golangci-lint run --timeout 10m --allow-serial-runners)
            done
            # On a CI runner CC is unset, so Go vets another GOOS with cgo off.
            # stdenv exports CC and buildGoModule CGO_ENABLED=1, which turn
            # it on and hand the host gcc a target it cannot build for.
            for goos in ${lib.concatStringsSep " " platforms}; do
              echo "go vet ($goos)"
              if [ "$goos" = linux ]; then
                go vet ${packages}
              else
                CGO_ENABLED=0 GOOS="$goos" go vet ${packages}
              fi
            done
            go test -count=1 ./internal/lint/
          '';
        };
      };
    };
}
