## assertions

*Type:*
anything



## services\.comin\.enable



Whether to run the comin service\.



*Type:*
boolean



*Default:*

```nix
false
```



## services\.comin\.package



The comin package to use\.



*Type:*
package



*Default:*

```nix
pkgs.comin
```



## services\.comin\.buildAttemptsLimit



Maximum number of build attempts before giving up\. When set to 0,
comin will retry forever on build failures\.



*Type:*
signed integer



*Default:*

```nix
0
```



## services\.comin\.buildConfirmer



The confirmer options for the build\.



*Type:*
submodule



*Default:*

```nix
{ }
```



## services\.comin\.buildConfirmer\.autoconfirm_duration



The autoconfirm timer duration in seconds\. After this
duration, the action is automatically confirmed\.



*Type:*
signed integer



*Default:*

```nix
120
```



## services\.comin\.buildConfirmer\.mode



The confirmer mode\. “without” immediately confirms
without any user interaction\. “manual” requires a user
confirmation\. “auto” automatically confirms after
waiting for the autoconfirm_duration\.



*Type:*
one of “without”, “auto”, “manual”



*Default:*

```nix
"without"
```



## services\.comin\.buildRetryTimer



Duration in seconds between each build retry attempt\.



*Type:*
signed integer



*Default:*

```nix
30
```



## services\.comin\.buildTimeout



Maximum duration in seconds for a Nix build before comin cancels it\.



*Type:*
signed integer



*Default:*

```nix
1800
```



## services\.comin\.debug



Whether to run comin in debug mode\. Be careful, secrets are shown!\.



*Type:*
boolean



*Default:*

```nix
false
```



## services\.comin\.deployConfirmer



The confirmer options for the deployment\.



*Type:*
submodule



*Default:*

```nix
{ }
```



## services\.comin\.deployConfirmer\.autoconfirm_duration



The autoconfirm timer duration in seconds\. After this
duration, the action is automatically confirmed\.



*Type:*
signed integer



*Default:*

```nix
120
```



## services\.comin\.deployConfirmer\.mode



The confirmer mode\. “without” immediately confirms
without any user interaction\. “manual” requires a user
confirmation\. “auto” automatically confirms after
waiting for the autoconfirm_duration\.



*Type:*
one of “without”, “auto”, “manual”



*Default:*

```nix
"without"
```



## services\.comin\.desktop\.enable



Whether to enable Whether to run the comin desktop service\. This user service send notifications over DBus…



*Type:*
boolean



*Default:*

```nix
false
```



*Example:*

```nix
true
```



## services\.comin\.desktop\.title



The notification title\.



*Type:*
string



*Default:*

```nix
"comin"
```



## services\.comin\.evalTimeout



Maximum duration in seconds for a Nix evaluation (flake/nix eval)
before comin cancels it\.



*Type:*
signed integer



*Default:*

```nix
1800
```



## services\.comin\.exporter



Options for the Prometheus exporter\.



*Type:*
submodule



*Default:*

```nix
{ }
```



## services\.comin\.exporter\.listen_address



Address to listen on for the Prometheus exporter\. Empty string will listen on all interfaces\.



*Type:*
string



*Default:*

```nix
""
```



## services\.comin\.exporter\.openFirewall



Open port in firewall for incoming connections to the Prometheus exporter\.



*Type:*
boolean



*Default:*

```nix
false
```



## services\.comin\.exporter\.port



Port to listen on for the Prometheus exporter\.



*Type:*
signed integer



*Default:*

```nix
4243
```



## services\.comin\.fetcher



Options for the fetcher\.



*Type:*
submodule



*Default:*

```nix
{ }
```



## services\.comin\.fetcher\.git



Configuration for the git fetcher\.



*Type:*
submodule



*Default:*

```nix
{ }
```



## services\.comin\.fetcher\.git\.gpgPublicKeyPaths



A list of GPG public key file paths\. Each of this file should contains an armored GPG key\.



*Type:*
list of string



*Default:*

```nix
[ ]
```



## services\.comin\.fetcher\.git\.remotes



Ordered list of repositories to pull\.



*Type:*
list of (submodule)



*Default:*

```nix
[ ]
```



## services\.comin\.fetcher\.git\.remotes\.\*\.auth



Authentication options\.



*Type:*
submodule



*Default:*

```nix
{ }
```



## services\.comin\.fetcher\.git\.remotes\.\*\.auth\.access_token_path



The path of the auth file\.



*Type:*
string



*Default:*

```nix
""
```



## services\.comin\.fetcher\.git\.remotes\.\*\.auth\.ssh_agent_sock_path



Path to the SSH agent socket for this remote\. When set,
enables SSH agent authentication for this remote\.



*Type:*
null or string



*Default:*

```nix
null
```



## services\.comin\.fetcher\.git\.remotes\.\*\.auth\.ssh_deploy_key_path



Path to the SSH private key used to authenticate to the Git remote\.



*Type:*
string



*Default:*

```nix
""
```



## services\.comin\.fetcher\.git\.remotes\.\*\.auth\.ssh_known_hosts_path



Path to the known_hosts file used to verify the SSH
host key of the Git remote\. Defaults to
/etc/ssh/ssh_known_hosts when unset\. The remote’s host
key must be present in this file\.



*Type:*
string



*Default:*

```nix
""
```



## services\.comin\.fetcher\.git\.remotes\.\*\.auth\.username



The username used to authenticate to the Git
remote repository\. Note that any non empty
username is valid on GitLab and GitHub\.



*Type:*
string



*Default:*

```nix
"comin"
```



## services\.comin\.fetcher\.git\.remotes\.\*\.branches



Branches to pull\.



*Type:*
submodule



*Default:*

```nix
{ }
```



## services\.comin\.fetcher\.git\.remotes\.\*\.branches\.main



The main branch to fetch\.



*Type:*
submodule



*Default:*

```nix
{ }
```



## services\.comin\.fetcher\.git\.remotes\.\*\.branches\.main\.name



The name of the main branch\.



*Type:*
string



*Default:*

```nix
"main"
```



## services\.comin\.fetcher\.git\.remotes\.\*\.branches\.main\.operation



The switch-to-configuration operation to do on this branch\.



*Type:*
one of “switch”, “test”, “boot”



*Default:*

```nix
"switch"
```



## services\.comin\.fetcher\.git\.remotes\.\*\.branches\.testing



The testing branch to fetch\.



*Type:*
submodule



*Default:*

```nix
{ }
```



## services\.comin\.fetcher\.git\.remotes\.\*\.branches\.testing\.name



The name of the testing branch\.



*Type:*
string



*Default:*

```nix
testing-${config.services.comin.hostname}
```



## services\.comin\.fetcher\.git\.remotes\.\*\.branches\.testing\.operation



The switch-to-configuration operation to do on this branch\.



*Type:*
one of “switch”, “test”, “boot”



*Default:*

```nix
"test"
```



## services\.comin\.fetcher\.git\.remotes\.\*\.name



The name of the remote\.



*Type:*
string



## services\.comin\.fetcher\.git\.remotes\.\*\.poller



The poller options\.



*Type:*
submodule



*Default:*

```nix
{ }
```



## services\.comin\.fetcher\.git\.remotes\.\*\.poller\.period



The poller period in seconds\.



*Type:*
signed integer



*Default:*

```nix
60
```



## services\.comin\.fetcher\.git\.remotes\.\*\.timeout



Git fetch timeout in seconds\.



*Type:*
signed integer



*Default:*

```nix
300
```



## services\.comin\.fetcher\.git\.remotes\.\*\.url



The URL of the repository\.



*Type:*
string



## services\.comin\.fetcher\.git\.repositorySubdir



Subdirectory in the repository, containing a default\.nix or a flake\.nix file\.



*Type:*
string



*Default:*

```nix
"."
```



## services\.comin\.fetcher\.git\.repositoryType



The type of the repository to fetch\. It can either contains a flake or a classical Nix expression\.



*Type:*
one of “flake”, “nix”



*Default:*

```nix
"flake"
```



## services\.comin\.fetcher\.git\.sshAllowedSignersPath



An OpenSSH allowed signers file path used to verify SSH-signed Git commits\.



*Type:*
null or string



*Default:*

```nix
null
```



## services\.comin\.fetcher\.git\.submodules



Whether to fetch and include Git submodules when cloning the repository\.
When enabled, this adds ?submodules=1 to the flake URL\.



*Type:*
boolean



*Default:*

```nix
false
```



## services\.comin\.fetcher\.git\.systemAttr



This is the attribute containing the machine toplevel
attribute\. Note this is only used when the repositoryType is
‘nix’\. When the repository type is ‘flake’, the attribute is
derived from the hostname\.



*Type:*
null or string



*Default:*

```nix
null
```



## services\.comin\.fetcher\.niks3



Configuration for the niks3 fetcher\.



*Type:*
submodule



*Default:*

```nix
{ }
```



## services\.comin\.fetcher\.niks3\.remotes



The niks3 remotes\. Exactly one remote is required when the
niks3 fetcher is used\.



*Type:*
attribute set of (submodule)



*Default:*

```nix
{ }
```



## services\.comin\.fetcher\.niks3\.remotes\.\<name>\.operation



The switch-to-configuration operation used to deploy the niks3 pin\.



*Type:*
one of “switch”, “test”, “boot”



*Default:*

```nix
"switch"
```



## services\.comin\.fetcher\.niks3\.remotes\.\<name>\.poller



The poller options\.



*Type:*
submodule



*Default:*

```nix
{ }
```



## services\.comin\.fetcher\.niks3\.remotes\.\<name>\.poller\.period



The poller period in seconds\.



*Type:*
signed integer



*Default:*

```nix
60
```



## services\.comin\.fetcher\.niks3\.remotes\.\<name>\.url



The URL of the niks3 pin: ` <cache-url>/pins/<name> `\.

comin deploys whatever this URL returns: it has to be
trusted as much as a Git remote\. Use ` https `, unless the
network is already trusted, such as a VPN\.



*Type:*
string



## services\.comin\.fetcher\.type



Either a git or niks3 fetcher\. Currently, it is not possible to use two fetchers at the same time\.
The niks3 fetcher is only supported on NixOS\.



*Type:*
one of “git”, “niks3”



*Default:*

```nix
"git"
```



## services\.comin\.grpc



Options for the gRPC server\.



*Type:*
submodule



*Default:*

```nix
{ }
```



## services\.comin\.grpc\.unix_socket_group



Group owner for the Unix socket\. If empty, no group change is performed\.



*Type:*
string



*Default:*

```nix
"users"
```



## services\.comin\.grpc\.unix_socket_mode



File permissions for the Unix socket (in octal)\.



*Type:*
string



*Default:*

```nix
"0770"
```



## services\.comin\.grpc\.unix_socket_path



Path to the Unix socket for gRPC communication\.



*Type:*
string



*Default:*

```nix
"/run/comin-grpc.sock"
```



## services\.comin\.hostname



The name of the configuration to evaluate and deploy\.
This value is used by comin to evaluate the flake output
nixosConfigurations\.“\<hostname>” or darwinConfigurations\.“\<hostname>”\.
Defaults to networking\.hostName - you MUST set either this option
or networking\.hostName in your configuration\.



*Type:*
string



*Default:*

```nix
config.networking.hostName
```



## services\.comin\.machineId



The expected machine-id of the machine configured by
comin\. If not null, the configuration is only deployed
when this specified machine-id is equal to the actual
machine-id\.
This is mainly useful for server migration: this allows
to migrate a configuration from a machine to another
machine (with different hardware for instance) without
impacting both\.
Note it is only used by comin at evaluation: it can not be
used with the niks3 fetcher\.



*Type:*
null or string



*Default:*

```nix
null
```



## services\.comin\.postBuildCommand



A path to a script executed after each
build (including builds that are already in the Nix store)\.
comin provides to the script the same environment variables as
for the post deployment command, with ` COMIN_PHASE ` set to
` build `\. The ` COMIN_STATUS ` is one of ` built `, ` failed ` or
` already built `\.



*Type:*
null or absolute path



*Default:*

```nix
null
```



*Example:*

```nix
pkgs.writers.writeBash "post-build" "echo $COMIN_GIT_SHA";

```



## services\.comin\.postDeploymentCommand



A path to a script executed after each
deployment\. comin provides to the script the following
environment variables: ` COMIN_PHASE ` (set to ` deploy `),
` COMIN_GIT_SHA `, ` COMIN_GIT_REF `, ` COMIN_GIT_MSG `,
` COMIN_HOSTNAME `, ` COMIN_GENERATION `, ` COMIN_STATUS `
(one of ` init `, ` running `, ` done ` or ` failed `) and
` COMIN_ERROR_MSG `\. The ` COMIN_GIT_* ` variables are empty
with the niks3 fetcher\.



*Type:*
null or absolute path



*Default:*

```nix
null
```



*Example:*

```nix
pkgs.writers.writeBash "post" "echo $COMIN_GIT_SHA";

```



## services\.comin\.retention



The deployments and profiles retention policies\.



*Type:*
submodule



*Default:*

```nix
{ }
```



## services\.comin\.retention\.deployment_any_capacity



Total number of deployment storepaths to keep\. Includes all
deployments regardless of status (including failed
deployments)\. This must to be higher than 3, to
ensure the booted, current and a new deployment are
preserved in the list\.



*Type:*
signed integer



*Default:*

```nix
5
```



## services\.comin\.retention\.deployment_boot_entry_capacity



Number of boot entries storepaths to keep\. Controls
how many successful deployments generating boot
entries (boot or switch operations) with unique
storepaths are retained\. This must be higher than 1
to ensure the booted deployment is preserved\.



*Type:*
signed integer



*Default:*

```nix
3
```



## services\.comin\.retention\.deployment_capacity



Maximum number of deployments to keep in
total\. This is used to control the number of
deployment kept in the history, even if they have
been garbage collected\.
This must to be higher than
deployment_boot_entry_capacity + deployment_successful_capacity + deployment_any_capacity\.



*Type:*
signed integer



*Default:*

```nix
12
```



## services\.comin\.retention\.deployment_successful_capacity



Number of successful deployment storepaths to keep\. Includes all deployments
with status=done, regardless of operation type\.



*Type:*
signed integer



*Default:*

```nix
3
```
