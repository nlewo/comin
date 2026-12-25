{ pkgs, module, ... }:
let
  # Only used to sign the paths of the binary cache of this test
  cacheKey = pkgs.runCommand "cache-key" { nativeBuildInputs = [ pkgs.nix ]; } ''
    mkdir $out
    export NIX_STATE_DIR=$TMPDIR
    nix-store --generate-binary-cache-key test-cache $out/secret $out/public
  '';
in
pkgs.testers.runNixOSTest {
  name = "comin-niks3";
  sshBackdoor.enable = true;
  nodes.machine =
    { pkgs, lib, ... }:
    {
      imports = [ module ];
      virtualisation.graphics = false;
      # Serves a binary cache and its pins, like niks3.
      systemd.services.cache = {
        wantedBy = [ "multi-user.target" ];
        preStart = "mkdir -p /srv/pins";
        serviceConfig.ExecStart = "${pkgs.python3}/bin/python3 -m http.server 8080 --bind 127.0.0.1 --directory /srv";
      };
      environment.etc.cache-key.source = cacheKey;
      nix = {
        settings = {
          sandbox = false;
          substituters = lib.mkForce [ "http://127.0.0.1:8080" ];
        };
        extraOptions = "!include /run/cache-key.conf";
      };
      services.comin = {
        enable = true;
        fetcher = {
          type = "niks3";
          niks3.remotes = {
            main = {
              url = "http://127.0.0.1:8080/pins/main";
              operation = "test";
              poller.period = 2;
            };
          };
        };
      };
      specialisation.pinned.configuration.environment.etc.pinned.text = "";
      system.stateVersion = "26.05";
    };
  testScript = ''
    start_all()

    machine.wait_for_unit("cache.service")
    machine.succeed("echo extra-trusted-public-keys = $(cat /etc/cache-key/public) > /run/cache-key.conf")
    machine.succeed("systemctl start comin")
    machine.wait_for_unit("comin.service")
    machine.succeed("systemctl is-active comin")
    machine.wait_until_succeeds("comin status", 10)

    # No pin yet: comin keeps polling and deploys nothing.
    machine.wait_until_succeeds("comin status | grep -q 'Error: unexpected HTTP status 404'", 30)

    # The /nix/store of the host is visible from the VM. So, the system to
    # deploy is a copy built in the VM: it only exists in the binary cache.
    machine.fail("test -e /etc/pinned")
    pinned = machine.succeed(
        "nix-build ${./copy-system.nix} --no-out-link --argstr system $(readlink -f /run/current-system/specialisation/pinned)"
    ).strip()
    machine.succeed(f"nix --extra-experimental-features nix-command copy --to 'file:///srv?secret-key=/etc/cache-key/secret' {pinned}")
    machine.succeed(f"nix-store --delete {pinned}")
    machine.fail(f"test -e {pinned}")

    # Pin this system, as CI does with `niks3 push --pin`.
    machine.succeed(f"echo {pinned} > /srv/pins/main")
    machine.wait_until_succeeds(f"test $(readlink -f /run/current-system) = {pinned}", 120)
    machine.succeed("test -e /etc/pinned")
    # comin status also reports the booted system as a succeeded deployment
    machine.wait_until_succeeds(f"comin status | grep -A5 'Deployment succeeded' | grep -q 'Pin {pinned} from main'", 120)
  '';
}
