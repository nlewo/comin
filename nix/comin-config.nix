{
  config,
  pkgs,
  lib,
  ...
}:
let
  cfg = config;
  yaml = pkgs.formats.yaml { };
in
rec {
  cominConfig = {
    hostname = cfg.services.comin.hostname;
    state_dir = "/var/lib/comin";
    repository_type = cfg.services.comin.repositoryType;
    repository_subdir = cfg.services.comin.repositorySubdir;
    submodules = cfg.services.comin.submodules;
    system_attr = cfg.services.comin.systemAttr;
    remotes = map (
      r:
      r
      // {
        auth = r.auth // {
          use_ssh_agent = r.auth.ssh_agent_sock_path != null;
        };
      }
    ) cfg.services.comin.remotes;
    exporter = {
      listen_address = cfg.services.comin.exporter.listen_address;
      port = cfg.services.comin.exporter.port;
    };
    grpc = {
      unix_socket_path = cfg.services.comin.grpc.unix_socket_path;
      unix_socket_mode = cfg.services.comin.grpc.unix_socket_mode;
      unix_socket_group = cfg.services.comin.grpc.unix_socket_group;
    };
    gpg_public_key_paths = cfg.services.comin.gpgPublicKeyPaths;
    build_confirmer = cfg.services.comin.buildConfirmer;
    deploy_confirmer = cfg.services.comin.deployConfirmer;
    retention = cfg.services.comin.retention;
    eval_timeout = cfg.services.comin.evalTimeout;
    build_timeout = cfg.services.comin.buildTimeout;
    build_attempts_limit = cfg.services.comin.buildAttemptsLimit;
    build_retry_timer = cfg.services.comin.buildRetryTimer;
    allow_force_push_main = cfg.services.comin.allowForcePushMain;
  }
  // (lib.optionalAttrs (cfg.services.comin.sshAllowedSignersPath != null) {
    ssh_allowed_signers_path = cfg.services.comin.sshAllowedSignersPath;
  })
  // (lib.optionalAttrs (cfg.services.comin.postDeploymentCommand != null) {
    post_deployment_command = cfg.services.comin.postDeploymentCommand;
  })
  // (lib.optionalAttrs (cfg.services.comin.postBuildCommand != null) {
    post_build_command = cfg.services.comin.postBuildCommand;
  });
  cominConfigYaml = yaml.generate "comin.yaml" cominConfig;
}
