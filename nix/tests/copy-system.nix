# Copies a system to a new store path, without nixpkgs. The references are
# discarded to not have to push the whole closure of the system to the
# binary cache.
{ system }:
derivation {
  name = builtins.substring 44 (-1) system;
  system = builtins.currentSystem;
  builder = "/run/current-system/sw/bin/bash";
  __structuredAttrs = true;
  unsafeDiscardReferences.out = true;
  args = [
    "-ec"
    ''
      export PATH=/run/current-system/sw/bin
      . $NIX_ATTRS_SH_FILE
      out=''${outputs[out]}
      cp -r --no-preserve=ownership ${system} $out
      chmod -R u+w $out
      find $out -type f -exec sed -i s,${system},$out,g {} +
    ''
  ];
}
