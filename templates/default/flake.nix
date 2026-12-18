{
  description = "A project shell with tuios";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
    tuios.url = "github:Gaurav-Gosain/tuios";
    tuios.inputs.nixpkgs.follows = "nixpkgs";
  };

  outputs =
    { nixpkgs, tuios, ... }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "aarch64-darwin"
      ];
      forEachSystem =
        f:
        nixpkgs.lib.genAttrs systems (
          system:
          f (
            import nixpkgs {
              inherit system;
              overlays = [ tuios.overlays.default ];
            }
          )
        );
    in
    {
      devShells = forEachSystem (pkgs: {
        default = pkgs.mkShell { packages = [ pkgs.tuios ]; };
      });
    };
}
