# overlays.default: tuios built from this flake's source against the
# consumer's nixpkgs. Self-contained: it needs no other overlay.
# Usage: nixpkgs.overlays = [ tuios.overlays.default ];
{ self, ... }:
{
  flake.overlays.default = final: _prev: {
    tuios = final.callPackage "${self}/tuios.nix" { pkgs = final; };
  };
}
