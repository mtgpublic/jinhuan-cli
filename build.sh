#!/bin/sh
set -eu
mkdir -p dist
for target in windows/amd64 linux/arm64 darwin/arm64 linux/amd64 darwin/amd64 windows/arm64; do
  os=${target%/*}
  arch=${target#*/}
  file=jinhuan-$os-$arch
  if [ "$os" = windows ]; then file=$file.exe; fi
  echo "$file"
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=false -ldflags="-s -w" -o "dist/$file" .
done
(cd dist && sha256sum jinhuan-* > SHA256SUMS)
