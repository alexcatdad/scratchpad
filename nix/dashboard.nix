# The dashboard as static files (index.html and hashed assets). It is a build
# input of the server package, which embeds it; nothing runs it at runtime.
{ lib, stdenvNoCC, callPackage }:

stdenvNoCC.mkDerivation (finalAttrs: {
  pname = "scratchpad-dashboard";
  version = "0.0.0-dev";

  src = lib.cleanSourceWith {
    src = ../.;
    filter = path: type:
      let name = baseNameOf path;
      in !(builtins.elem name [ "node_modules" "dist" "backend" ".git" "test-results" ]);
  };

  nativeBuildInputs = [ (callPackage ./bun-node.nix { }) ];
  dontConfigure = true;

  passthru.nodeModules = callPackage ./node-modules.nix { };

  buildPhase = ''
    runHook preBuild
    export HOME=$TMPDIR
    cp -r ${finalAttrs.passthru.nodeModules}/. .
    chmod -R u+w .
    patchShebangs node_modules apps/web/node_modules
    bun run --filter @scratchpad/web build
    runHook postBuild
  '';

  # Vite writes the build where the Go module embeds it from.
  installPhase = ''
    runHook preInstall
    test -f backend/internal/httpapi/dashboard/dist/index.html
    cp -r backend/internal/httpapi/dashboard/dist $out
    runHook postInstall
  '';

  meta.description = "Scratchpad dashboard static build";
})
