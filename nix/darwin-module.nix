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
    assertions = [
      {
        assertion = cfg.services.comin.fetcher.type != "niks3";
        message = "The niks3 fetcher (`services.comin.fetcher.type`) is only supported on NixOS.";
      }
    ];

    environment.systemPackages = [ package ];
    launchd.daemons.comin = {
      command = lib.concatStringsSep " " (
        [
          (lib.getExe package)
        ]
        ++ (lib.optionals cfg.services.comin.debug [ "--debug" ])
        ++ [
          "run"
          "--config"
          "${cominConfigYaml}"
        ]
      );
      serviceConfig = {
        Label = "com.github.nlewo.comin";
        KeepAlive = true;
        RunAtLoad = true;
        StandardErrorPath = "/var/log/comin.log";
        StandardOutPath = "/var/log/comin.log";
        EnvironmentVariables = {
          PATH = lib.makeBinPath [
            config.nix.package
            pkgs.git
            pkgs.openssh
          ];
        };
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
