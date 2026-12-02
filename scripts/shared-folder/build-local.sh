#!/usr/bin/env bash
# Build cloudreve (backend + embedded frontend) from $SRC/{cloudreve,cloudreve-frontend} into $OUT/cloudreve.
# Needs go, node 22, yarn 1, rsync, zip. SKIP_TSC=1 skips the type check (upstream does not pass it).
set -euo pipefail
[ -f ~/.local/opt/env.sh ] && source ~/.local/opt/env.sh
export COREPACK_ENABLE_DOWNLOAD_PROMPT=0
SRC=${SRC:-/mnt/c/dev/cloudreve-dev}
OUT=${OUT:-$HOME/build}
mkdir -p "$OUT"

rsync -a --delete --exclude node_modules --exclude build --exclude .git "$SRC/cloudreve-frontend/" "$OUT/frontend/"
rsync -a --delete --exclude .git --exclude assets --exclude application/statics/assets.zip "$SRC/cloudreve/" "$OUT/backend/"

cd "$OUT/frontend"
# Local builds fetch packages from the npmmirror registry directly (same tarballs and hashes).
sed -i 's#https://registry.yarnpkg.com/#https://registry.npmmirror.com/#g; s#https://registry.npmjs.org/#https://registry.npmmirror.com/#g' yarn.lock
if [ ! -f node_modules/.yarn-integrity ]; then
  for i in 1 2 3; do
    env -u http_proxy -u https_proxy -u HTTP_PROXY -u HTTPS_PROXY \
      yarn install --frozen-lockfile --network-timeout 600000 --registry https://registry.npmmirror.com && break
    sleep 5
  done
fi
if [ "${SKIP_TSC:-0}" != 1 ]; then
  npx tsc --noEmit -p tsconfig.json
fi
npm pkg set version=4.19.1
NODE_OPTIONS=--max-old-space-size=8192 yarn run build

cd "$OUT"
rm -rf "$OUT/backend/assets" && mkdir -p "$OUT/backend/assets"
cp -r "$OUT/frontend/build" "$OUT/backend/assets/build"
(cd "$OUT/backend" && rm -f application/statics/assets.zip && zip -qr application/statics/assets.zip assets/build)

cd "$OUT/backend"
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X github.com/cloudreve/Cloudreve/v4/application/constants.BackendVersion=4.19.1 -X github.com/cloudreve/Cloudreve/v4/application/constants.LastCommit=$(cd $SRC/cloudreve && git rev-parse --short HEAD)-shared" -o "$OUT/cloudreve" .
ls -la "$OUT/cloudreve"
