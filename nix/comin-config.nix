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

    fetcher.type = cfg.services.comin.fetcher.type;
    fetcher.git.repository_type = cfg.services.comin.fetcher.git.repositoryType;
    fetcher.git.repository_subdir = cfg.services.comin.fetcher.git.repositorySubdir;
    fetcher.git.submodules = cfg.services.comin.fetcher.git.submodules;
    fetcher.git.system_attr = cfg.services.comin.fetcher.git.systemAttr;
    fetcher.git.gpg_public_key_paths = cfg.services.comin.fetcher.git.gpgPublicKeyPaths;
    fetcher.git.ssh_allowed_signers_path = cfg.services.comin.fetcher.git.sshAllowedSignersPath;
    fetcher.git.remotes = map (
      r:
      r
      // {
        auth = r.auth // {
          use_ssh_agent = r.auth.ssh_agent_sock_path != null;
        };
      }
    ) cfg.services.comin.fetcher.git.remotes;

    fetcher.niks3.remotes = cfg.services.comin.fetcher.niks3.remotes;

    exporter = {
      listen_address = cfg.services.comin.exporter.listen_address;
      port = cfg.services.comin.exporter.port;
    };
    grpc = {
      unix_socket_path = cfg.services.comin.grpc.unix_socket_path;
      unix_socket_mode = cfg.services.comin.grpc.unix_socket_mode;
      unix_socket_group = cfg.services.comin.grpc.unix_socket_group;
    };
    build_confirmer = cfg.services.comin.buildConfirmer;
    deploy_confirmer = cfg.services.comin.deployConfirmer;
    retention = cfg.services.comin.retention;
    eval_timeout = cfg.services.comin.evalTimeout;
    build_timeout = cfg.services.comin.buildTimeout;
    build_attempts_limit = cfg.services.comin.buildAttemptsLimit;
    build_retry_timer = cfg.services.comin.buildRetryTimer;
  }
  // (lib.optionalAttrs (cfg.services.comin.postDeploymentCommand != null) {
    post_deployment_command = cfg.services.comin.postDeploymentCommand;
  })
  // (lib.optionalAttrs (cfg.services.comin.postBuildCommand != null) {
    post_build_command = cfg.services.comin.postBuildCommand;
  });
  cominConfigYaml = yaml.generate "comin.yaml" cominConfig;
}
