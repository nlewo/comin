{
  config,
  pkgs,
  lib,
  ...
}:
with lib;
with types;
let
  cfg = config.services.comin;
  niks3Remote = submodule {
    options = {
      url = mkOption {
        type = str;
        description = ''
          The URL of the niks3 pin: `<cache-url>/pins/<name>`.

          comin deploys whatever this URL returns: it has to be
          trusted as much as a Git remote. Use `https`, unless the
          network is already trusted, such as a VPN.
        '';
      };
      operation = mkOption {
        type = enum [
          "switch"
          "test"
          "boot"
        ];
        default = "switch";
        description = ''
          The switch-to-configuration operation used to deploy the niks3 pin.
        '';
      };
      poller = mkOption {
        default = { };
        description = "The poller options.";
        type = submodule {
          options = {
            period = mkOption {
              type = int;
              default = 60;
              description = ''
                The poller period in seconds.
              '';
            };
          };
        };
      };
    };
  };
  fetcherNiks3Options = submodule {
    options = {
      remotes = mkOption {
        type = attrsOf niks3Remote;
        default = { };
        description = ''
          The niks3 remotes. Exactly one remote is required when the
          niks3 fetcher is used.
        '';
      };
    };
  };

  fetcherGitOptions =
    with lib;
    with types;
    submodule {
      options = {
        repositoryType = mkOption {
          type = enum [
            "flake"
            "nix"
          ];
          default = "flake";
          description = ''
            The type of the repository to fetch. It can either contains a flake or a classical Nix expression.
          '';
        };
        repositorySubdir = mkOption {
          type = str;
          default = ".";
          description = ''
            Subdirectory in the repository, containing a default.nix or a flake.nix file.
          '';
        };
        systemAttr = mkOption {
          type = nullOr str;
          default = null;
          description = ''
            This is the attribute containing the machine toplevel
            attribute. Note this is only used when the repositoryType is
            'nix'. When the repository type is 'flake', the attribute is
            derived from the hostname.
          '';
        };
        submodules = mkOption {
          type = bool;
          default = false;
          description = ''
            Whether to fetch and include Git submodules when cloning the repository.
            When enabled, this adds ?submodules=1 to the flake URL.
          '';
        };
        gpgPublicKeyPaths = mkOption {
          description = "A list of GPG public key file paths. Each of this file should contains an armored GPG key.";
          type = listOf str;
          default = [ ];
        };
        sshAllowedSignersPath = mkOption {
          description = "An OpenSSH allowed signers file path used to verify SSH-signed Git commits.";
          type = nullOr str;
          default = null;
        };
        remotes = mkOption {
          description = "Ordered list of repositories to pull.";
          default = [ ];
          type = listOf (submodule {
            options = {
              name = mkOption {
                type = str;
                description = ''
                  The name of the remote.
                '';
              };
              url = mkOption {
                type = str;
                description = ''
                  The URL of the repository.
                '';
              };
              auth = mkOption {
                description = "Authentication options.";
                default = { };
                type = submodule {
                  options = {
                    access_token_path = mkOption {
                      type = str;
                      default = "";
                      description = ''
                        The path of the auth file.
                      '';
                    };
                    username = mkOption {
                      type = str;
                      default = "comin";
                      description = ''
                        The username used to authenticate to the Git
                        remote repository. Note that any non empty
                        username is valid on GitLab and GitHub.
                      '';
                    };
                    ssh_deploy_key_path = mkOption {
                      type = str;
                      default = "";
                      description = ''
                        Path to the SSH private key used to authenticate to the Git remote.
                      '';
                    };
                    ssh_known_hosts_path = mkOption {
                      type = str;
                      default = "";
                      description = ''
                        Path to the known_hosts file used to verify the SSH
                        host key of the Git remote. Defaults to
                        /etc/ssh/ssh_known_hosts when unset. The remote's host
                        key must be present in this file.
                      '';
                    };
                    ssh_agent_sock_path = mkOption {
                      type = nullOr str;
                      default = null;
                      description = ''
                        Path to the SSH agent socket for this remote. When set,
                        enables SSH agent authentication for this remote.
                      '';
                    };
                  };
                };
              };
              timeout = mkOption {
                type = int;
                default = 300;
                description = ''
                  Git fetch timeout in seconds.
                '';
              };
              branches = mkOption {
                description = "Branches to pull.";
                default = { };
                type = submodule {
                  options = {
                    main = mkOption {
                      default = { };
                      description = "The main branch to fetch.";
                      type = submodule {
                        options = {
                          name = mkOption {
                            type = str;
                            default = "main";
                            description = "The name of the main branch.";
                          };
                          operation = mkOption {
                            type = enum [
                              "switch"
                              "test"
                              "boot"
                            ];
                            default = "switch";
                            description = "The switch-to-configuration operation to do on this branch.";
                          };
                        };
                      };
                    };
                    testing = mkOption {
                      default = { };
                      description = "The testing branch to fetch.";
                      type = submodule {
                        options = {
                          name = mkOption {
                            type = str;
                            default = "testing-${config.services.comin.hostname}";
                            defaultText = lib.literalExpression "testing-\${config.services.comin.hostname}";
                            description = "The name of the testing branch.";
                          };
                          operation = mkOption {
                            type = enum [
                              "switch"
                              "test"
                              "boot"
                            ];
                            default = "test";
                            description = "The switch-to-configuration operation to do on this branch.";
                          };
                        };
                      };
                    };
                  };
                };
              };
              poller = mkOption {
                default = { };
                description = "The poller options.";
                type = submodule {
                  options = {
                    period = mkOption {
                      type = types.int;
                      default = 60;
                      description = ''
                        The poller period in seconds.
                      '';
                    };
                  };
                };
              };
            };
          });
        };
      };
    };
in
{
  imports = [
    (lib.mkRenamedOptionModule
      [ "services" "comin" "flakeSubdirectory" ]
      [ "services" "comin" "fetcher" "git" "repositorySubdir" ]
    )
    (lib.mkRenamedOptionModule
      [ "services" "comin" "repositorySubdir" ]
      [ "services" "comin" "fetcher" "git" "repositorySubdir" ]
    )
    (lib.mkRenamedOptionModule
      [ "services" "comin" "repositoryType" ]
      [ "services" "comin" "fetcher" "git" "repositoryType" ]
    )
    (lib.mkRenamedOptionModule
      [ "services" "comin" "submodules" ]
      [ "services" "comin" "fetcher" "git" "submodules" ]
    )
    (lib.mkRenamedOptionModule
      [ "services" "comin" "systemAttr" ]
      [ "services" "comin" "fetcher" "git" "systemAttr" ]
    )
    (lib.mkRenamedOptionModule
      [ "services" "comin" "remotes" ]
      [ "services" "comin" "fetcher" "git" "remotes" ]
    )
    (lib.mkRenamedOptionModule
      [ "services" "comin" "gpgPublicKeyPaths" ]
      [ "services" "comin" "fetcher" "git" "gpgPublicKeyPaths" ]
    )
    (lib.mkRenamedOptionModule
      [ "services" "comin" "sshAllowedSignersPath" ]
      [ "services" "comin" "fetcher" "git" "sshAllowedSignersPath" ]
    )
    (lib.mkIf cfg.enable {
      assertions = [
        {
          assertion = cfg.hostname != null && cfg.hostname != "";
          message = "You must set `networking.hostName` or `services.comin.hostname` explicitly in your NixOS configuration.";
        }
        {
          assertion =
            cfg.fetcher.git.repositoryType == "nix"
            || cfg.fetcher.git.repositoryType == "flake" && cfg.fetcher.git.systemAttr == null;
          message = "When the `services.comin.fetcher.git.repositoryType` is `flake`, the configuration attribute `services.comin.fetcher.git.systemAttr` must not be set.";
        }
        {
          assertion =
            cfg.fetcher.git.repositoryType == "flake"
            || cfg.fetcher.git.repositoryType == "nix" && cfg.fetcher.git.systemAttr != null;
          message = "When the `services.comin.fetcher.git.repositoryType` is `nix`, the configuration attribute `services.comin.fetcher.git.systemAttr` must be set.";
        }
        {
          assertion = cfg.fetcher.type == "niks3" -> length (attrNames cfg.fetcher.niks3.remotes) == 1;
          message = "When the `services.comin.fetcher.type` is `niks3`, exactly one remote must be set in `services.comin.fetcher.niks3.remotes`.";
        }
        {
          assertion = cfg.fetcher.type == "git" -> cfg.fetcher.niks3.remotes == { };
          message = "`services.comin.fetcher.niks3.remotes` is only used when `services.comin.fetcher.type` is `niks3`.";
        }
        {
          assertion = cfg.fetcher.type == "niks3" -> cfg.machineId == null;
          message = "`services.comin.machineId` is checked at evaluation: it can not be used when `services.comin.fetcher.type` is `niks3`.";
        }
      ];
    })
  ];
  options =
    with lib;
    with types;
    {
      services.comin = {
        enable = mkOption {
          type = types.bool;
          default = false;
          description = ''
            Whether to run the comin service.
          '';
        };
        package = lib.mkPackageOption pkgs "comin" { };
        hostname = mkOption {
          type = str;
          default = config.networking.hostName;
          defaultText = lib.literalExpression "config.networking.hostName";
          description = ''
            The name of the configuration to evaluate and deploy.
            This value is used by comin to evaluate the flake output
            nixosConfigurations."<hostname>" or darwinConfigurations."<hostname>".
            Defaults to networking.hostName - you MUST set either this option
            or networking.hostName in your configuration.
          '';
        };
        fetcher = mkOption {
          description = "Options for the fetcher.";
          default = { };
          type = submodule {
            options = {
              type = mkOption {
                type = enum [
                  "git"
                  "niks3"
                ];
                default = "git";
                description = ''
                  Either a git or niks3 fetcher. Currently, it is not possible to use two fetchers at the same time.
                  The niks3 fetcher is only supported on NixOS.
                '';
              };
              git = mkOption {
                type = fetcherGitOptions;
                default = { };
                description = ''
                  Configuration for the git fetcher.
                '';
              };
              niks3 = mkOption {
                type = fetcherNiks3Options;
                default = { };
                description = ''
                  Configuration for the niks3 fetcher.
                '';
              };
            };
          };
        };
        evalTimeout = mkOption {
          type = int;
          default = 1800;
          description = ''
            Maximum duration in seconds for a Nix evaluation (flake/nix eval)
            before comin cancels it.
          '';
        };
        buildTimeout = mkOption {
          type = int;
          default = 1800;
          description = ''
            Maximum duration in seconds for a Nix build before comin cancels it.
          '';
        };
        buildAttemptsLimit = mkOption {
          type = int;
          default = 0;
          description = ''
            Maximum number of build attempts before giving up. When set to 0,
            comin will retry forever on build failures.
          '';
        };
        buildRetryTimer = mkOption {
          type = int;
          default = 30;
          description = ''
            Duration in seconds between each build retry attempt.
          '';
        };
        exporter = mkOption {
          description = "Options for the Prometheus exporter.";
          default = { };
          type = submodule {
            options = {
              listen_address = mkOption {
                type = str;
                description = ''
                  Address to listen on for the Prometheus exporter. Empty string will listen on all interfaces.
                '';
                default = "";
              };
              port = mkOption {
                type = int;
                description = ''
                  Port to listen on for the Prometheus exporter.
                '';
                default = 4243;
              };
              openFirewall = mkOption {
                type = types.bool;
                default = false;
                description = ''
                  Open port in firewall for incoming connections to the Prometheus exporter.
                '';
              };
            };
          };
        };
        grpc = mkOption {
          description = "Options for the gRPC server.";
          default = { };
          type = submodule {
            options = {
              unix_socket_path = mkOption {
                type = str;
                default = "/run/comin-grpc.sock";
                description = ''
                  Path to the Unix socket for gRPC communication.
                '';
              };
              unix_socket_mode = mkOption {
                type = str;
                default = "0770";
                description = ''
                  File permissions for the Unix socket (in octal).
                '';
              };
              unix_socket_group = mkOption {
                type = str;
                default = "users";
                description = ''
                  Group owner for the Unix socket. If empty, no group change is performed.
                '';
              };
            };
          };
        };
        debug = mkOption {
          type = types.bool;
          default = false;
          description = ''
            Whether to run comin in debug mode. Be careful, secrets are shown!.
          '';
        };
        machineId = mkOption {
          type = types.nullOr types.str;
          default = null;
          description = ''
             The expected machine-id of the machine configured by
             comin. If not null, the configuration is only deployed
             when this specified machine-id is equal to the actual
             machine-id.
             This is mainly useful for server migration: this allows
             to migrate a configuration from a machine to another
             machine (with different hardware for instance) without
            impacting both.
             Note it is only used by comin at evaluation: it can not be
             used with the niks3 fetcher.
          '';
        };
        postDeploymentCommand = mkOption {
          description = ''
            A path to a script executed after each
            deployment. comin provides to the script the following
            environment variables: `COMIN_PHASE` (set to `deploy`),
            `COMIN_GIT_SHA`, `COMIN_GIT_REF`, `COMIN_GIT_MSG`,
            `COMIN_HOSTNAME`, `COMIN_GENERATION`, `COMIN_STATUS`
            (one of `init`, `running`, `done` or `failed`) and
            `COMIN_ERROR_MSG`. The `COMIN_GIT_*` variables are empty
            with the niks3 fetcher.
          '';
          type = nullOr path;
          default = null;
          example = lib.literalExpression ''
            pkgs.writers.writeBash "post" "echo $COMIN_GIT_SHA";
          '';
        };
        postBuildCommand = mkOption {
          description = ''
            A path to a script executed after each
            build (including builds that are already in the Nix store).
            comin provides to the script the same environment variables as
            for the post deployment command, with `COMIN_PHASE` set to
            `build`. The `COMIN_STATUS` is one of `built`, `failed` or
            `already built`.
          '';
          type = nullOr path;
          default = null;
          example = lib.literalExpression ''
            pkgs.writers.writeBash "post-build" "echo $COMIN_GIT_SHA";
          '';
        };
        buildConfirmer = mkOption {
          description = "The confirmer options for the build.";
          default = { };
          type = submodule {
            options = {
              mode = mkOption {
                type = enum [
                  "without"
                  "auto"
                  "manual"
                ];
                default = "without";
                description = ''
                  The confirmer mode. "without" immediately confirms
                  without any user interaction. "manual" requires a user
                  confirmation. "auto" automatically confirms after
                  waiting for the autoconfirm_duration.
                '';
              };
              autoconfirm_duration = mkOption {
                type = int;
                default = 120;
                description = ''
                  The autoconfirm timer duration in seconds. After this
                  duration, the action is automatically confirmed.
                '';
              };

            };
          };
        };
        deployConfirmer = mkOption {
          description = "The confirmer options for the deployment.";
          default = { };
          type = submodule {
            options = {
              mode = mkOption {
                type = enum [
                  "without"
                  "auto"
                  "manual"
                ];
                default = "without";
                description = ''
                  The confirmer mode. "without" immediately confirms
                  without any user interaction. "manual" requires a user
                  confirmation. "auto" automatically confirms after
                  waiting for the autoconfirm_duration.
                '';
              };
              autoconfirm_duration = mkOption {
                type = int;
                default = 120;
                description = ''
                  The autoconfirm timer duration in seconds. After this
                  duration, the action is automatically confirmed.
                '';
              };

            };
          };
        };
        desktop = {
          enable = mkEnableOption "Whether to run the comin desktop service. This user service send notifications over DBus.";
          title = mkOption {
            type = str;
            default = "comin";
            description = "The notification title.";
          };
        };
        retention = mkOption {
          description = "The deployments and profiles retention policies.";
          default = { };
          type = submodule {
            options = {
              deployment_boot_entry_capacity = mkOption {
                type = int;
                default = 3;
                description = ''

                  Number of boot entries storepaths to keep. Controls
                  how many successful deployments generating boot
                  entries (boot or switch operations) with unique
                  storepaths are retained. This must be higher than 1
                  to ensure the booted deployment is preserved.
                '';
              };
              deployment_successful_capacity = mkOption {
                type = int;
                default = 3;
                description = ''
                  Number of successful deployment storepaths to keep. Includes all deployments
                  with status=done, regardless of operation type.
                '';
              };
              deployment_any_capacity = mkOption {
                type = int;
                default = 5;
                description = ''
                  Total number of deployment storepaths to keep. Includes all
                  deployments regardless of status (including failed
                  deployments). This must to be higher than 3, to
                  ensure the booted, current and a new deployment are
                  preserved in the list.
                '';
              };
              deployment_capacity = mkOption {
                type = int;
                default = 12;
                description = ''
                  Maximum number of deployments to keep in
                  total. This is used to control the number of
                  deployment kept in the history, even if they have
                  been garbage collected.
                  This must to be higher than
                  deployment_boot_entry_capacity + deployment_successful_capacity + deployment_any_capacity.
                '';
              };
            };
          };
        };
      };
    };
}
