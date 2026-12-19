#!/bin/sh
# Rebuild the offline reader from the same Go compiler as cmd/sprig.
set -eu
export GOTOOLCHAIN=local GOWORK=off GOPROXY=off
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
GOOS=js GOARCH=wasm go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$tmp/say.wasm" ./cmd/play
python3 - "$tmp/say.wasm" "$(go env GOROOT)" <<'PY'
from pathlib import Path
from base64 import b64encode
import gzip,json,sys
wasm,go=map(Path, sys.argv[1:])
runtime=go/'lib/wasm/wasm_exec.js'
if not runtime.exists():
    runtime=go/'misc/wasm/wasm_exec.js'
out=Path('cmd/play/page.html').read_text()
content={
    'SEED':json.dumps(Path('bootstrap/seed.sprig').read_text()).replace('</','<\\/'),
    'COMPILER':json.dumps(Path('bootstrap/compiler.sprig').read_text()).replace('</','<\\/'),
    'REWRITER':json.dumps(Path('bootstrap/rewrite.sprig').read_text()).replace('</','<\\/'),
    'QUINE':json.dumps(Path('examples/quine.sprig').read_text()).replace('</','<\\/'),
    'NOTICE':(go/'LICENSE').read_text(),
    'RUNTIME':runtime.read_text(),
    'WASM':b64encode(gzip.compress(wasm.read_bytes(),compresslevel=8,mtime=0)).decode(),
}
for name,value in content.items():
    key='@@'+name+'@@'
    assert out.count(key)==1, key
    out=out.replace(key,value)
sys.stdout.buffer.write(out.encode())
PY
