# Module outputs. homeModules is the name nix flake check knows;
# homeManagerModules is kept as an alias for consumers that use the older
# name.
{ self, ... }:
let
  home = import ./home-manager.nix { inherit self; };
  nixos = import ./nixos.nix { inherit self; };
  darwin = import ./darwin.nix { inherit self; };
in
{
  flake = {
    nixosModules = {
      default = nixos;
      tuios = nixos;
    };
    homeModules = {
      default = home;
      tuios = home;
    };
    homeManagerModules = {
      default = home;
      tuios = home;
    };
    darwinModules = {
      default = darwin;
      tuios = darwin;
    };
  };
}
