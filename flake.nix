{
  description = "Comin - GitOps for NixOS Machines";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs";
  inputs.treefmt-nix.url = "github:numtide/treefmt-nix";
  inputs.flake-compat = {
    url = "github:NixOS/flake-compat";
    flake = false;
  };

  outputs =
    {
      self,
      nixpkgs,
      treefmt-nix,
      flake-compat,
    }:
    let
      systems = [
        "aarch64-linux"
        "x86_64-linux"
        "aarch64-darwin"
        "x86_64-darwin"
      ];
      forAllSystems = nixpkgs.lib.genAttrs systems;
      nixpkgsFor = forAllSystems (system: nixpkgs.legacyPackages.${system});
      optionsDocFor = forAllSystems (
        system: import ./nix/module-options-doc.nix (nixpkgsFor."${system}")
      );
      treefmtStack = forAllSystems (
        system:
        treefmt-nix.lib.evalModule nixpkgsFor.${system} {
          projectRootFile = "flake.nix";
          programs.nixfmt.enable = true;
          programs.nixfmt.package = nixpkgsFor.${system}.nixfmt;
        }
      );
      setDefaultPackage =
        {
          config,
          lib,
          pkgs,
          ...
        }:
        let
          cfg = config.services.comin;
          inherit (pkgs.stdenv.hostPlatform) system;
        in
        {
          assertions = lib.mkIf cfg.enable [
            {
              assertion = cfg.package == pkgs.emptyFile -> lib.elem system (lib.attrNames self.packages);
              message = "comin: ${system} is not supported by the Flake.";
            }
          ];

          services.comin.package = lib.mkDefault (
            pkgs.comin or self.packages."${pkgs.stdenv.hostPlatform.system}".comin or pkgs.emptyFile
          );
        };
    in
    {
      overlays.default = final: prev: import ./nix/overlay.nix final prev;

      formatter = forAllSystems (system: treefmtStack.${system}.config.build.wrapper);

      packages = forAllSystems (system: {
        comin = nixpkgsFor."${system}".callPackage ./nix/package.nix { };
        default = self.packages."${system}".comin;
        generate-module-options = optionsDocFor."${system}".optionsDocCommonMarkGenerator;
      });
      checks = forAllSystems (system: {
        module-options-doc = optionsDocFor."${system}".checkOptionsDocCommonMark;
        # I don't understand why nix flake check does't build packages.default
        package = self.packages."${system}".comin;
        formatting = treefmtStack.${system}.config.build.check self;
        lint = import ./nix/lint.nix {
          pkgs = nixpkgsFor."${system}";
          comin = self.packages."${system}".comin;
        };
      });

      nixosModules = {
        comin = {
          imports = [
            ./nix/module.nix
            setDefaultPackage
          ];
        };

        default = self.nixosModules.comin;
      };

      darwinModules = {
        comin = {
          imports = [
            ./nix/darwin-module.nix
            setDefaultPackage
          ];
        };
      };

      devShells = forAllSystems (
        system:
        let
          pkgs = nixpkgsFor.${system};
        in
        {
          default = pkgs.mkShell {
            nativeBuildInputs = [ treefmtStack.${system}.config.build.wrapper ];
            buildInputs = with pkgs; [
              go
              godef
              gopls
              golangci-lint
              protobuf
              protoc-gen-go
              protoc-gen-go-grpc
              buf
            ];
          };
        }
      );
    };
}
