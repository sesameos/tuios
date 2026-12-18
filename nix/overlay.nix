# overlays.default: tuios built from this flake's source against the
# consumer's nixpkgs. Self-contained: it needs no other overlay.
# Usage: nixpkgs.overlays = [ tuios.overlays.default ];
#
# lib.configure: the settings wrapper the modules install (nix/lib.nix), for
# a consumer that wraps tuios without a module system.
# Usage: tuios.lib.configure { inherit pkgs; package = pkgs.tuios; settings = { ... }; }
{ self, ... }:
{
  flake = {
    overlays.default = final: _prev: {
      tuios = final.callPackage "${self}/tuios.nix" { pkgs = final; };
    };
    lib = import ./lib.nix;
  };
}
