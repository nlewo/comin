{
  description = "Comin - GitOps for NixOS Machines";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs";
  inputs.treefmt-nix.url = "github:numtide/treefmt-nix";
  inputs.flake-compat = {
    url = "github:NixOS/flake-compat";
    flake = false;
  };
  inputs.lanzaboote = {
    url = "github:nlewo/lanzaboote/genlist";
    inputs.nixpkgs.follows = "nixpkgs";
  };

  outputs =
    {
      self,
      nixpkgs,
      treefmt-nix,
      flake-compat,
      lanzaboote,
    }:
    let
      systems = [
        "aarch64-linux"
        "x86_64-linux"
        "aarch64-darwin"
        "x86_64-darwin"
      ];
      forAllSystems = nixpkgs.lib.genAttrs systems;
      nixpkgsFor = forAllSystems (
        system:
        import nixpkgs {
          inherit system;
          overlays = [
            self.overlays.default
            self.overlays.tools
          ];
        }
      );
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
    in
    {
      overlays = {
        default = import nix/overlay;
        tools = import nix/overlay/tools.nix;
      };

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
        lanzaboote-test = import ./tests/lanzaboote.nix {
          inherit (nixpkgsFor."${system}") lib;
          inherit self;
          nixpkgsFor = nixpkgsFor;
          lanzaboote = lanzaboote.nixosModules.lanzaboote;
          lanzabootePackage = lanzaboote.packages."${system}".lzbt;
          cominPackage = self.packages."${system}".comin;
        };
        comin-test = import ./tests/comin.nix {
          inherit (nixpkgsFor."${system}") lib;
          inherit self;
          nixpkgsFor = nixpkgsFor;
          cominPackage = self.packages."${system}".comin;
        };
      });
      # This is only used by NixOS tests
      nixosConfigurations = {
        lanzaboote-test = self.checks.x86_64-linux.lanzaboote-test.nodes.lanzaboote-test;
      };
      nixosModules = {
        comin = ./nix/module.nix;
        default = self.nixosModules.comin;
      };
      darwinModules.comin = ./nix/darwin-module.nix;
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
