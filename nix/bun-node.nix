# Bun as `node`, so patchShebangs rewrites `#!/usr/bin/env node` tool bins to
# Bun; the project runs on Bun alone.
{ runCommand, bun }:

runCommand "bun-node" { } ''
  mkdir -p $out/bin
  ln -s ${bun}/bin/bun $out/bin/bun
  ln -s ${bun}/bin/bun $out/bin/node
''
