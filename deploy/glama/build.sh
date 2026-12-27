#!/bin/sh
# Run from the repository root in Glama's Linux build environment.
set -eu

version=go1.26.12
grep -Fxq "toolchain $version" go.mod || {
    echo 'Update the Glama toolchain and checksums to match go.mod' >&2
    exit 1
}
case "$(uname -m)" in
    x86_64) arch=amd64
        sha=625e6b3f7170876645a980a9c5813c1bba8b3182ba2d06f002b8dcbb599b9f1f ;;
    aarch64|arm64) arch=arm64
        sha=f9d17b1a3568a74cf5ff519f43de64dd6b90460fb0fc875324b3df8aba991428 ;;
    *) echo 'Unsupported Glama build architecture' >&2; exit 1 ;;
esac

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
curl -fsSL --retry 3 "https://go.dev/dl/$version.linux-$arch.tar.gz" -o "$work/go.tar.gz"
printf '%s  %s\n' "$sha" "$work/go.tar.gz" | sha256sum -c -
tar -xzf "$work/go.tar.gz" -C "$work"
export GOTOOLCHAIN=local CGO_ENABLED=0 GOCACHE="$work/cache" GOMODCACHE="$work/mod"
"$work/go/bin/go" build -modcacherw -mod=readonly -tags glama -trimpath -buildvcs=false \
    -ldflags="-s -w" -o ./things-demo ./server
