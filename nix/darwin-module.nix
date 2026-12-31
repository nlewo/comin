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

  inherit (cfg.services.comin) package;
in
{
  imports = [ ./module-options.nix ];
  config = lib.mkIf cfg.services.comin.enable {
    environment.systemPackages = [ package ];
    # The start script holds everything that can change between two
    # configurations: comin, its settings and its tools.
    environment.etc."comin/start".source = pkgs.writeShellScript "comin-start" ''
      export PATH=${
        lib.makeBinPath [
          config.nix.package
          pkgs.git
          pkgs.openssh
        ]
      }
      exec ${
        lib.escapeShellArgs (
          [ (lib.getExe package) ]
          ++ lib.optionals cfg.services.comin.debug [ "--debug" ]
          ++ [
            "run"
            "--config"
            "${cominConfigYaml}"
          ]
        )
      }
    '';

    # nix-darwin unloads a service when its plist changes, which kills comin
    # and the activation it is running. This plist only names the system
    # profile, so it stays the same and comin restarts itself afterwards.
    launchd.daemons.comin = {
      command = "${config.system.profile}/etc/comin/start";
      serviceConfig = {
        Label = "com.github.nlewo.comin";
        KeepAlive = true;
        RunAtLoad = true;
        StandardErrorPath = "/var/log/comin.log";
        StandardOutPath = "/var/log/comin.log";
      };
    };

    system.activationScripts.comin.text = ''
      mkdir -p /var/lib/comin
      chown root:wheel /var/lib/comin
      chmod 755 /var/lib/comin
    '';

    # Override launchd reload behavior for comin service to prevent hanging
    # Comin manages its own restart through the deployment process
    system.activationScripts.extraActivation.text = lib.mkAfter ''
      # Skip automatic reload of comin service - it manages its own lifecycle
      if [ -f /Library/LaunchDaemons/com.github.nlewo.comin.plist ]; then
        # Ensure service is loaded but don't restart during activation
        /bin/launchctl load -w /Library/LaunchDaemons/com.github.nlewo.comin.plist 2>/dev/null || true

        # Check if the service is actually running, if not start it
        if ! /bin/launchctl list | grep -q "com.github.nlewo.comin"; then
          echo "Comin service not running, starting it..."
          /bin/launchctl start com.github.nlewo.comin || true
        fi
      fi
    '';
  };
}
