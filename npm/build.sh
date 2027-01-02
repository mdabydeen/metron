#!/bin/sh
# Builds the npm package from a published GitHub release into npm/dist.
# Usage: npm/build.sh 0.4.0   then: npm publish ./npm/dist
set -eu
version=$1
here=$(cd "$(dirname "$0")" && pwd)
dist=$here/dist
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

gh release download "v$version" -R mdabydeen/metron -D "$tmp"
(cd "$tmp" && shasum -a 256 -c checksums.txt >/dev/null)

rm -rf "$dist"
mkdir -p "$dist/bin"
for target in darwin_amd64 darwin_arm64 linux_amd64 linux_arm64 windows_amd64 windows_arm64; do
  case $target in
    windows_*) archive=$tmp/metron_${version}_$target.zip ;;
    *) archive=$tmp/metron_${version}_$target.tar.gz ;;
  esac
  gh attestation verify "$archive" -R mdabydeen/metron >/dev/null
  mkdir "$tmp/$target" "$dist/bin/$target"
  case $target in
    windows_*) unzip -q "$archive" -d "$tmp/$target"; cp "$tmp/$target/metron.exe" "$dist/bin/$target/" ;;
    *) tar -xzf "$archive" -C "$tmp/$target"; cp "$tmp/$target/metron" "$dist/bin/$target/" ;;
  esac
done
cp "$tmp/linux_amd64/LICENSE" "$tmp/linux_amd64/NOTICE" "$dist/"
cp "$here/metron.js" "$here/package.json" "$here/README.md" "$dist/"
chmod 755 "$dist/metron.js"
cd "$dist" && npm version --no-git-tag-version --allow-same-version "$version"
