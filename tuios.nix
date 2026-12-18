{ pkgs, ... }:

let
  canRun = pkgs.stdenv.buildPlatform.canExecute pkgs.stdenv.hostPlatform;
  shellIntegrationDir = "share/tuios/shell-integration";
  rexLua = "share/tuios/rex/tuios.lua";
in
pkgs.buildGo127Module rec {
  pname = "tuios";
  # The version is the newest docs/release-notes/vX.Y.Z.md in the tree. Each
  # release tags the commit that adds its notes, so the tag carries its own
  # version, and nothing has to be bumped after the tag (#2548).
  version =
    let
      notes = builtins.attrNames (builtins.readDir ./docs/release-notes);
      tags = builtins.filter (n: builtins.match "v[0-9]+\\.[0-9]+\\.[0-9]+" n != null) (
        map (pkgs.lib.removeSuffix ".md") notes
      );
    in
    pkgs.lib.last (builtins.sort (a: b: builtins.compareVersions a b < 0) tags);

  src = ./.;

  # Only build the main binaries; e2e/ and other packages carry
  # build tags (//go:build e2e) and are not standalone binaries.
  subPackages = [
    "cmd/tuios"
    "cmd/tuios-web"
  ];

  # The build sandbox has no network, so Go cannot fetch a newer toolchain
  # there: the nixpkgs Go must be at least the go line in go.mod (1.27.3).
  # buildGo127Module builds with go_1_27, which is 1.27.3 in the pinned
  # nixpkgs. The toolchain line in go.mod may be newer: "local" needs only
  # the go line. The default go there is still 1.26. "local" makes a Go that is too old fail with that plain message
  # instead of a failed download.
  env.GOTOOLCHAIN = "local";

  # The checks run the cmd/tuios tests, and some of them call git to check
  # branch names.
  nativeCheckInputs = [ pkgs.git ];

  nativeBuildInputs = [
    pkgs.installShellFiles
    pkgs.jq
  ];

  # The shell integration scripts and Rex's tuios.lua are written by the
  # binary that judges them (tuios shell-integration write, tuios integration
  # render rex), so they are always this build's; lib.configure names them as
  # [shell] integration_dir and [rex] lua. jq -j writes the rendered text
  # exactly, with no newline of its own. A cross build cannot run the binary,
  # so it has neither and claims neither.
  postInstall = pkgs.lib.optionalString canRun ''
    installShellCompletion --cmd tuios \
      --bash <($out/bin/tuios completion bash) \
      --zsh <($out/bin/tuios completion zsh) \
      --fish <($out/bin/tuios completion fish)
    $out/bin/tuios shell-integration write "$out/${shellIntegrationDir}"
    mkdir -p "$out/$(dirname ${rexLua})"
    HOME="$TMPDIR" $out/bin/tuios integration render rex \
      | jq -j '.files[] | select(.path == "tuios.lua") | .content' > "$out/${rexLua}"
    test -s "$out/${rexLua}"
  '';

  passthru = pkgs.lib.optionalAttrs canRun { inherit shellIntegrationDir rexLua; };

  # tuios --version reports the release rather than "dev". Release archives
  # spell the version without the v, and so does this.
  ldflags = [
    "-s"
    "-w"
    "-X main.version=${pkgs.lib.removePrefix "v" version}"
    "-X main.builtBy=nix"
  ];

  # tuios:allow-build The Nix package does not read
  # scripts/noinline-packages.txt yet, so it is the larger binary, as go
  # install gives. Setting GOFLAGS here broke the build in CI, and the cause
  # is not found (docs/perf.md, "Binary size budget").

  # go.work makes the app and the Go libraries in this repository (such as
  # progstatus/) one workspace, so this build uses the library folders, as CI
  # does. go mod vendor refuses a workspace, so the module derivation runs go
  # work vendor. The e2e suite and the CI plugin leave the workspace, so
  # their dependencies stay out of the vendor directory and out of
  # vendorHash. The smaller workspace is a file of its own that GOWORK names,
  # so go.work stays as the repository declares it (internal/lint reads it).
  postPatch = ''
    cp go.work package.work
    cp go.work.sum package.work.sum
    go work edit -dropuse=./e2e/tui -dropuse=./plugins/ci package.work
    export GOWORK="$PWD/package.work"
  '';
  modBuildPhase = ''
    runHook preBuild
    go work vendor
    runHook postBuild
  '';

  # This has to be updated each time dependencies are updated.
  vendorHash = "sha256-aP5L1UCfRHGbyKXWU9Ta6A6z2oRnSRr2+zykh67Exlk=";

  meta = {
    description = "Terminal UI Operating System: a terminal window manager with a session daemon";
    homepage = "https://github.com/Gaurav-Gosain/tuios";
    changelog = "https://github.com/Gaurav-Gosain/tuios/blob/main/docs/release-notes/${version}.md";
    license = pkgs.lib.licenses.mit;
    mainProgram = "tuios";
    platforms = pkgs.lib.platforms.linux ++ pkgs.lib.platforms.darwin;
  };
}
