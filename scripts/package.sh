#!/usr/bin/env bash
# Builds DriveX and produces dist/: .deb, .rpm and a tarball for the AUR
# drivex-bin package. Usage: scripts/package.sh 0.1.0
set -euo pipefail
cd "$(dirname "$0")/.."

export VERSION="${1:?uso: scripts/package.sh <versión>, p. ej. 0.1.0}"
if [[ ! "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "versión inválida: $VERSION" >&2
  exit 1
fi

./scripts/build.sh
rm -rf dist && mkdir -p dist

nfpm package --config packaging/nfpm.yaml --packager deb --target dist/
nfpm package --config packaging/nfpm.yaml --packager rpm --target dist/

# Tarball for the AUR: same files, laid out for install(1).
stage="dist/drivex-$VERSION"
mkdir -p "$stage"
cp build/bin/DriveX "$stage/drivex"
cp packaging/drivex.desktop LICENSE "$stage/"
cp -r assets/icons "$stage/"
tar -C dist -czf "dist/drivex-$VERSION-linux-amd64.tar.gz" "drivex-$VERSION"
rm -rf "$stage"

(cd dist && sha256sum ./*.deb ./*.rpm ./*.tar.gz > SHA256SUMS)
ls -lh dist
