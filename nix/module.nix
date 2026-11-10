{ self }:
{
  config,
  pkgs,
  lib,
  ...
}:
let
  cfg = config;
  cominConfigLib = import ./comin-config.nix { inherit config pkgs lib; };
  inherit (cominConfigLib) cominConfigYaml;

  inherit (pkgs.stdenv.hostPlatform) system;
  inherit (cfg.services.comin) package;

  remoteWithAuth = lib.findFirst (r: r.auth.access_token_path != "") null cfg.services.comin.remotes;

  # This is needed because Nix's flake fetcher shells out to git for
  # submodule operations, and git has no other way to authenticate.
  gitAskpass = pkgs.writeShellScript "comin-git-askpass" ''
    case "$1" in
      Username*) echo "${remoteWithAuth.auth.username}" ;;
      Password*) cat "${remoteWithAuth.auth.access_token_path}" ;;
    esac
  '';
in
{
  imports = [ ./module-options.nix ];
  config = lib.mkIf cfg.services.comin.enable {
    assertions = [
      {
        assertion = package != null;
        message = "`services.comin.package` cannot be null.";
      }
      # If the package is null and our `system` isn't supported by the Flake, it's probably safe to show this error message
      {
        assertion = package == null -> lib.elem system (lib.attrNames self.packages);
        message = "comin: ${system} is not supported by the Flake.";
      }
      # Assert that all remotes with ssh_agent_sock_path set have the same value
      {
        assertion =
          let
            remotesWithSock = lib.filter (r: r.auth.ssh_agent_sock_path != null) cfg.services.comin.remotes;
            uniquePaths = lib.unique (map (r: r.auth.ssh_agent_sock_path) remotesWithSock);
          in
          lib.length uniquePaths <= 1;
        message = "comin: all remotes must use the same ssh_agent_sock_path value";
      }
    ]
    ++ lib.forEach cfg.services.comin.remotes (remote: {
      assertion = !(remote.auth.access_token_path != "" && remote.auth.ssh_deploy_key_path != "");
      message = "comin: remote `${remote.name}` sets both `auth.access_token_path` and `auth.ssh_deploy_key_path`; set at most one.";
    })
    ++ lib.forEach cfg.services.comin.remotes (remote: {
      assertion = !(remote.auth.ssh_agent_sock_path != null && remote.auth.ssh_deploy_key_path != "");
      message = "comin: remote `${remote.name}` sets both `auth.ssh_agent_sock_path` and `auth.ssh_deploy_key_path`; set at most one.";
    })
    ++ lib.optionalAttrs (cfg.services.comin.retention.deployment_boot_entry_capacity != null) {
      assertions = [
        {
          assertion = cfg.services.comin.retention.deployment_boot_entry_capacity > 1;
          message = "comin: `services.comin.retention.deployment_boot_entry_capacity` must be greater than 1.";
        }
      ];
    }
    ++ lib.optionalAttrs (cfg.services.comin.retention.deployment_any_capacity != null) {
      assertions = [
        {
          assertion = cfg.services.comin.retention.deployment_any_capacity > 3;
          message = "comin: `services.comin.retention.deployment_any_capacity` must be greater than 3.";
        }
      ];
    }
    ++ lib.optionalAttrs (cfg.services.comin.retention.deployment_capacity != null) {
      assertions = [
        {
          assertion = cfg.services.comin.retention.deployment_capacity > (
            cfg.services.comin.retention.deployment_boot_entry_capacity
            + cfg.services.comin.retention.deployment_successful_capacity
            + cfg.services.comin.retention.deployment_any_capacity
          );
          message = "comin: `services.comin.retention.deployment_capacity` must be greater than the sum of deployment_boot_entry_capacity, deployment_successful_capacity, and deployment_any_capacity.";
        }
      ];
    }    ];
=======
          message = "comin: `services.comin.retention.deployment_capacity` must be greater than the sum of deployment_boot_entry_capacity, deployment_successful_capacity, and deployment_any_capacity.";
        }
      ];
    }

    systemd.user.services.comin-desktop = lib.mkIf cfg.services.comin.desktop.enable {
      wantedBy = [ "graphical-session.target" ];
      path = [ pkgs.libnotify ];
      serviceConfig = {
        ExecStart = ''${lib.getExe package} desktop --title "${cfg.services.comin.desktop.title}"'';
      };
    };

    environment.systemPackages = [ package ];
    networking.firewall.allowedTCPPorts = lib.optional cfg.services.comin.exporter.openFirewall cfg.services.comin.exporter.port;
    # Use package from overlay first, then Flake package if available
    services.comin.package = lib.mkDefault pkgs.comin or self.packages.${system}.comin or null;
    systemd.services.comin = {
      wantedBy = [ "multi-user.target" ];
      path = [
        config.nix.package
        config.programs.ssh.package
      ];
      # The comin service is restarted by comin itself when it
      # detects the unit file changed.
      restartIfChanged = false;
      environment = {
        CURL_CA_BUNDLE = cfg.security.pki.caBundle;
      }
      // cfg.networking.proxy.envVars
      // (lib.optionalAttrs (cfg.services.comin.submodules && remoteWithAuth != null) {
        GIT_ASKPASS = gitAskpass;
      })
      # Set SSH_AUTH_SOCK if any remote has ssh_agent_sock_path configured
      // (lib.optionalAttrs
        (builtins.any (r: r.auth.ssh_agent_sock_path != null) cfg.services.comin.remotes)
        {
          SSH_AUTH_SOCK =
            (builtins.elemAt (builtins.filter (
              r: r.auth.ssh_agent_sock_path != null
            ) cfg.services.comin.remotes) 0).auth.ssh_agent_sock_path;
        }
      );
      serviceConfig = {
        ExecStart =
          (lib.getExe package)
          + (lib.optionalString cfg.services.comin.debug " --debug ")
          + " run "
          + "--config ${cominConfigYaml}";
        Restart = "always";
      };
    };
  };
}
