# Release Notes

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Breaking Changes

- The Nix overlay must now be explicitly added to your configuration ([#214](https://github.com/nlewo/comin/pull/214)). Previously it was automatically included. Add the following to your configuration:
  ```nix
  nixpkgs.overlays = [ comin.overlays.default ];
  ```

### Added

- **niks3 support**: Deploy the systems pinned in a [niks3](https://github.com/Mic92/niks3) binary cache, without evaluating or building them on the machine ([howto](./howtos.md#how-to-deploy-from-a-niks3-pin), [#261](https://github.com/nlewo/comin/pull/261))

### Changed

- The Git options have been moved to `services.comin.fetcher.git` ([#261](https://github.com/nlewo/comin/pull/261)). The previous names are still supported but emit a warning:
  - `remotes`, `repositoryType`, `systemAttr`, `submodules`, `gpgPublicKeyPaths` and `sshAllowedSignersPath` are now in `fetcher.git`
  - `repositorySubdir` and `flakeSubdirectory` are now `fetcher.git.repositorySubdir`

## [v0.15.0] - 2026-12-15

### Added

- **Post-build command support**: Run custom commands after successful builds ([#188](https://github.com/nlewo/comin/pull/188), [#199](https://github.com/nlewo/comin/pull/199))
- **Builder retry mechanism**: Configurable retry duration and build attempts limit ([#203](https://github.com/nlewo/comin/pull/203), [#209](https://github.com/nlewo/comin/pull/209), [#218](https://github.com/nlewo/comin/pull/218))
- **Default NixOS module**: Added default module for easier NixOS integration ([#226](https://github.com/nlewo/comin/pull/226))
- **Darwin system profile support**: System profile activation for macOS ([#232](https://github.com/nlewo/comin/pull/232), [#239](https://github.com/nlewo/comin/pull/239))
- **SSH agent support**: Reintroduced SSH agent for Git operations ([#252](https://github.com/nlewo/comin/pull/252))
- **Host key algorithms negotiation**: Support for negotiating SSH host key algorithms from known_hosts ([#249](https://github.com/nlewo/comin/pull/249))
- **Desktop notifications**: Notify when reboot is pending at connection ([#247](https://github.com/nlewo/comin/pull/247))
- **Access token reloading**: Reload access tokens before each fetch ([#242](https://github.com/nlewo/comin/pull/242))
- **gRPC socket permissions**: Exposed permissions and group configuration for gRPC socket ([#218](https://github.com/nlewo/comin/pull/218))

### Changed

- **Desktop notifications**: Set application name from --title flag

### Fixed

- Desktop service crash-loop on startup notification failure
- Builder didn't resume after being suspended
- Race conditions in builder
- Deployment latest submit command
- Testing branch error message
- Don't record builds cancelled by newer commits as failed
- SSH host key algorithms negotiation

### Contributors

- Akshay Kakatkar ([@KakatkarAkshay](https://github.com/KakatkarAkshay))
- Antoine Eiche ([@nlewo](https://github.com/nlewo))
- asymmetric ([@asymmetric](https://github.com/asymmetric))
- gitman-101111 ([@gitman-101111](https://github.com/gitman-101111))
- John Merchant ([@johnmerchant](https://github.com/johnmerchant))
- kleinbem ([@kleinbem](https://github.com/kleinbem))
- Kohei Wada ([@Kohei-Wada](https://github.com/Kohei-Wada))
- Lorenzo Manacorda ([@LorenzoManacorda](https://github.com/LorenzoManacorda))
- Lucas ([@Keyruu](https://github.com/Keyruu))
- LuoChen ([@luochen1990](https://github.com/luochen1990))
- natsukium ([@natsukium](https://github.com/natsukium))
- Patrick Hütter ([@PatrickHuetter](https://github.com/PatrickHuetter))
- Paul Bertin ([@paulbertin](https://github.com/paulbertin))
- Ryo Kusnadi ([@RyoKusnadi](https://github.com/RyoKusnadi))
- Saran Kumar ([@sarankumar1325](https://github.com/sarankumar1325))

## [v0.14.0] - 2025-07-19

### Added

- **SSH commit signature verification**: Support for verifying Git commits signed with SSH keys ([#171](https://github.com/nlewo/comin/pull/171)
- **SSH key authentication**: Support for SSH key authentication for Git operations ([#168](https://github.com/nlewo/comin/pull/168))
- Customizable build and evaluation timeouts ([#174](https://github.com/nlewo/comin/pull/174))
- Support for switch inhibitors ([#156](https://github.com/nlewo/comin/pull/156))

### Changed

- `deployent submit-latest` command replacing `switch-latest` ([#152](https://github.com/nlewo/comin/pull/152))
- Use bare local repository for git operations ([#154](https://github.com/nlewo/comin/pull/154))

### Contributors

- Antoine Eiche ([@nlewo](https://github.com/nlewo))
- Arunesh Dwivedi ([@AruneshDwivedi](https://github.com/AruneshDwivedi))
- Bas Nijholt ([@basnijholt](https://github.com/basnijholt))
- Cameron Ackerman ([@camja014](https://github.com/camja014))
- Eli Saado ([@elisaado](https://github.com/elisaado))
- Krzysztof Kuśmierczyk ([@krzysztofkusmierczyk](https://github.com/krzysztofkusmierczyk))
- Lucas ([@Keyruu](https://github.com/Keyruu))

## [v0.13.0] - 2026-05-07

### Added

- `comin watch` command for monitoring repositories
- Fetcher support to watch functionality
- Support for proxies ([#150](https://github.com/nlewo/comin/pull/150))

### Changed

- Use a bare local repository for git operations ([#154](https://github.com/nlewo/comin/pull/154))
- CLI: improved messages ([#145](https://github.com/nlewo/comin/pull/145))

### Fixed

- Desktop: fix typo ([#145](https://github.com/nlewo/comin/pull/145))

## [v0.12.0] - 2026-03-24

### Added

- **Git submodule support**: comin now fetches and initializes Git submodules
  ([#141](https://github.com/nlewo/comin/pull/141)) — Lucas ([@Keyruu](https://github.com/Keyruu))

### Contributors

- lewo ([@nlewo](https://github.com/nlewo))
- Lucas ([@Keyruu](https://github.com/Keyruu))

## [v0.11.0] - 2026-02-18

### Added

- New gauge metrics `comin_is_suspended` and `comin_need_to_reboot` to follow
  Prometheus best-practices.

### Deprecated

- `comin_host_info` is deprecated and will be removed in the next release. Use
  `comin_need_to_reboot` and `comin_is_suspended` instead.
