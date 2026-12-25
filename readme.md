# comin - GitOps for NixOS Servers and Laptops

**comin** is a NixOS deployment tool operating in pull mode. Running
on a machine, it periodically polls Git repositories and deploys the
NixOS configuration associated to the machine.

## Main features

- :snowflake: Git push to deploy NixOS configurations (or [nix-darwin](./docs/howtos.md#how-to-deploy-a-nix-darwin-configuration))
- :handshake: Support flake and [non-flake](./docs/howtos.md#how-to-use-comin-without-nix-flake) repositories
- :construction: Support testing branches to [try changes](./docs/howtos.md#how-to-test-a-nixos-configuration-change)
- :rocket: Poll [multiple Git remotes](./docs/generated-module-options.md#servicescominfetchergitremotes) to avoid SPOF
- :postbox: Support [machines migrations](./docs/howtos.md#how-to-migrate-a-configuration-from-a-machine-to-another-one)
- :fast_forward: Fast iterations with [local remotes](./docs/howtos.md#iterate-faster-with-local-repository)
- :satellite: Observable via [Prometheus metrics](./docs/generated-module-options.md#servicescominexporter)
- :pushpin: Create and delete system profiles
- :lock: Optionally check GPG and SSH [Git commit signatures](./docs/howtos.md#check-git-commit-signatures)
- :zap: Deploy prebuilt systems [from a niks3 pin](./docs/howtos.md#how-to-deploy-from-a-niks3-pin), without local evaluation
- [All others features](./docs/features.md)

## Quick start

This is a basic NixOS `system.nix` example:

```nix
let
  # For demonstration purposes; prefer a ‘Nix input pinner’ for
  # dependencies as these URLs aren’t pure or stable over time:
  inputs = {
    nixpkgs = builtins.fetchTarball "https://channels.nixos.org/nixpkgs-unstable/nixexprs.tar.xz";
    comin = builtins.fetchTarball "https://github.com/nlewo/comin/archive/refs/heads/main.tar.gz";
  };
in
import "${inputs.nixpkgs}/nixos" {
  configuration = {
    imports = [
     "${inputs.comin}/nix/module.nix"
    ];

    nixpkgs.overlays = [
      (import "${inputs.comin}/nix/overlay")
    ];

    services.comin = {
      enable = true;
      fetcher.git.remotes = [{
        name = "origin";
        url = "https://gitlab.com/your/infra.git";
        branches.main.name = "main";
      }];
    };
  };
}
```

This is a basic `flake.nix` example (requires `experimental-features = flakes`):

```nix
{
  inputs = {
    nixpkgs.url = "github:nixOS/nixpkgs";
    comin = {
      url = "github:nlewo/comin";
      inputs.nixpkgs.follows = "nixpkgs";
    };
  };
  outputs = { self, nixpkgs, comin }: {
    nixosConfigurations = {
      myMachine = nixpkgs.lib.nixosSystem {
        system = "x86_64-linux";
        modules = [
          {
            nixpkgs.overlays = [
              comin.overlays.default
            ];
          }
          comin.nixosModules.comin
          ({
            services.comin = {
              enable = true;
              fetcher.git.remotes = [{
                name = "origin";
                url = "https://gitlab.com/your/infra.git";
                branches.main.name = "main";
              }];
            };
          })
        ];
      };
    };
  };
}
```

This enables a systemd service, which periodically pulls the `main`
branch of the repository `https://gitlab.com/your/infra.git` and
deploys the NixOS configuration corresponding to the machine hostname
`myMachine`.

A new commit in the `main` branch of the repository
`https://gitlab.com/your/infra.git` is then deployed in the next 60
seconds.

Comin exposes much more options which are described in the [generated
documentation](https://github.com/nlewo/comin/blob/main/docs/generated-module-options.md).

## Documentation

- [Release notes](./docs/release-notes.md)
- [Howtos](./docs/howtos.md)
- [Advanced Configuraion](./docs/advanced-config.md)
- [Authentication](./docs/authentication.md)
- [Comin module options](./docs/generated-module-options.md)
- [Design](./docs/design.md)
- [Contribute](./docs/contribute.md)

## Community

We have a Matrix room at [https://matrix.to/#/#nixos-comin:matrix.org](https://matrix.to/#/#nixos-comin:matrix.org).
