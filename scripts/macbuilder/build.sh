#!/bin/bash
# The SSH session receives a tar stream on stdout. Keep all build logs on stderr.
set -euo pipefail
exec 3>&1 >&2
[[ $(uname -sm) == 'Darwin arm64' ]] || { echo 'Expected an Apple Silicon Mac'; exit 1; }
export PATH="$PATH:$HOME/.g/go/bin:/usr/local/go/bin:/opt/homebrew/bin:/usr/local/bin"
export CGO_ENABLED=0 COPYFILE_DISABLE=1 GOWORK=off
unset MYGO_UPDATER_PRIVATE_KEY MYGO_UPDATER_PRIVATE_KEY_FILE
work=$PWD
scratch=${TMPDIR:-/tmp}
mkdir "$work/zip" "$work/update" "$work/tmp"
# Only reusable Go caches may outlive this build. Keep GOPATH and temporary
# files isolated even when the login account has its own Go workspace.
cache="$work"
if [[ ${1:-} == --keep-cache ]]; then
    cache="$HOME/Library/Caches/jjgo-macbuilder"
    (umask 077; mkdir -p "$cache")
    echo "Mac Go cache: $cache"
fi
export TMPDIR="$work/tmp" GOTMPDIR="$work/tmp" GOPATH="$work/go"
export GOCACHE="$cache/go-build" GOMODCACHE="$cache/mod" GOFLAGS=-modcacherw
cd src
go run ./scripts/release -platform darwin/arm64 3>&-

verify_bundle() {
    codesign --verify --deep --strict --verbose=2 "$1"
    codesign -d --verbose=4 "$1" 2>&1 | grep -Fx 'Signature=adhoc'
}

verify_bundle build/darwin-arm64/jjgo.app
cd build/release
images=(jjgo-*-darwin-arm64.dmg)
[[ ${#images[@]} == 1 ]]
base=${images[0]%.dmg}
[[ $base =~ ^jjgo-[0-9][a-zA-Z0-9.+-]*-darwin-arm64$ ]]
files=("$base.dmg" "$base-portable.zip" "$base.tar.gz" SHA256SUMS)
for file in "${files[@]}"; do
    [[ -f "$file" && ! -L "$file" && -s "$file" ]]
done
shasum -a 256 -c SHA256SUMS
ditto -x -k "$base-portable.zip" "$work/zip"
verify_bundle "$work/zip/jjgo.app"
tar -xzf "$base.tar.gz" -C "$work/update"
verify_bundle "$work/update/jjgo.app"

# Keep the mount point outside the source tree, even if detaching fails.
mount=$(mktemp -d "${scratch%/}/jjgo-dmg.XXXXXXXX")
trap 'rmdir "$mount" 2>/dev/null || true' EXIT
diskutil image attach --readOnly --mountOptions nobrowse --mountPoint "$mount" "$base.dmg"
trap 'diskutil eject "$mount" && rmdir "$mount" || true' EXIT
ditto "$mount/jjgo.app" "$work/jjgo.app"
diskutil eject "$mount"
trap - EXIT
rmdir "$mount" 2>/dev/null || true
verify_bundle "$work/jjgo.app"

tar --format ustar -cf - "${files[@]}" >&3
