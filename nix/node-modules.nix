# Every node_modules tree from bun.lock as one fixed-output derivation.
# Optional native packages are installed for every OS and CPU, so the output
# and its hash are the same on all systems. Update outputHash when bun.lock or
# nixpkgs' bun changes; the mismatch error prints the new value.
{ lib, stdenvNoCC, bun }:

let
  fs = lib.fileset;
in
stdenvNoCC.mkDerivation {
  name = "scratchpad-node-modules";

  src = fs.toSource {
    root = ../.;
    fileset = fs.unions [
      ../package.json
      ../bun.lock
      ../bunfig.toml
      ../apps/web/package.json
      ../apps/docs/package.json
      ../packages/clients/typescript/package.json
      ../packages/clients/generator/package.json
    ];
  };

  nativeBuildInputs = [ bun ];
  dontConfigure = true;

  buildPhase = ''
    runHook preBuild
    export HOME=$TMPDIR
    bun install --frozen-lockfile --ignore-scripts --no-progress --os='*' --cpu='*' --libc=glibc
    runHook postBuild
  '';

  installPhase = ''
    runHook preInstall
    mkdir $out
    find . -type d -name node_modules -prune -exec cp -r --parents {} $out \;
    runHook postInstall
  '';

  dontFixup = true;
  outputHashMode = "recursive";
  outputHashAlgo = "sha256";
  outputHash = "sha256-QOo+yXleZskrTVcVFhJSIBSpx44w572ZpBLYfBSImis=";
}
