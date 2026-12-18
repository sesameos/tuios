# nix flake init -t github:Gaurav-Gosain/tuios
{
  flake.templates = {
    default = {
      path = ../templates/default;
      description = "A project shell with tuios from the tuios overlay";
      welcomeText = ''
        # tuios

        Run `nix develop` (or `direnv allow`) and start `tuios`.
        For a NixOS, Home Manager or nix-darwin setup, import
        `tuios.nixosModules.default`, `tuios.homeModules.default` or
        `tuios.darwinModules.default` and set `programs.tuios.enable`.
      '';
    };
  };
}
