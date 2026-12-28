#!/usr/bin/env bash
# Makes the files of a release in dist/<version>: the server and command line for
# Linux, the command line for Windows and macOS, with the console, documents, the
# licences of everything included, and checksums. Publishes nothing.
# The same commit gives the same files. Usage: scripts/release.sh v1.2.3
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1:-}
[[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[a-z0-9.]+)?$ ]] || { echo "usage: scripts/release.sh v1.2.3" >&2; exit 2; }
out=dist/$version
[ ! -e "$out" ] || { echo "release: $out exists already" >&2; exit 1; }
[ -s internal/web/dist/index.html ] || { echo "release: the console is not built: cd web && npm ci && npm run build" >&2; exit 1; }
targets=(linux/amd64 linux/arm64 windows/amd64 darwin/amd64 darwin/arm64)
export CGO_ENABLED=0 # one file that runs everywhere, on Alpine too
umask 022
stage=$(mktemp -d) # left to the system to clean up
mkdir -p "$out"

licences() {
  local target module dir f
  printf 'Licences of the software inside peergate %s\n' "$version"
  printf '\n==== Go\n\n'
  cat "$(go env GOROOT)/LICENSE"
  for target in "${targets[@]}"; do
    GOOS=${target%/*} GOARCH=${target#*/} go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/peergate
  done | sort -u | while read -r module number dir; do
    printf '\n==== %s %s\n\n' "$module" "$number"
    f=$(find "$dir" -maxdepth 1 -type f \( -iname 'LICEN[SC]E*' -o -iname 'COPYING*' -o -iname 'NOTICE*' \) | sort)
    [ -n "$f" ] || { echo "release: $module has no licence file" >&2; return 1; }
    xargs -d '\n' cat <<<"$f"
  done
  for module in react react-dom scheduler; do
    printf '\n==== %s (console)\n\n' "$module"
    cat "web/node_modules/$module/LICENSE"
  done
}
licences >"$stage/LICENSES.txt"
# Only what the lock file knows goes into the console; a new package must be added above.
built=$(node -p 'Object.entries(require("./web/package-lock.json").packages).filter(([k,v])=>k&&!v.dev).map(([k])=>k.replace(/.*node_modules\//,"")).sort().join(" ")')
[ "$built" = "react react-dom scheduler" ] || { echo "release: licences of the console are missing: $built" >&2; exit 1; }

time=$(git log -1 --format=%ct)
for target in "${targets[@]}"; do
  os=${target%/*} arch=${target#*/}
  name=peergate_${version#v}_${os}_$arch
  mkdir -m 755 "$stage/$name"
  program=peergate
  [ "$os" != windows ] || program=peergate.exe
  GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=false \
    -ldflags "-s -w -X github.com/muskec06/peergate/internal/version.Version=${version#v}" -o "$stage/$name/$program" ./cmd/peergate
  cp LICENSE THIRD_PARTY.md "$stage/LICENSES.txt" "$stage/$name/"
  mkdir "$stage/$name/docs"
  for f in docs/*.md docs/deploy docs/tr docs/images; do
    case $f in
      docs/PROJECT.md | docs/STATUS.md | docs/DECISIONS.md) ;; # for the development only
      *) cp -r "$f" "$stage/$name/docs/" ;;
    esac
  done
  cp -r examples "$stage/$name/"
  [ "$os" != linux ] || { mkdir "$stage/$name/deploy" && cp -r deploy/systemd "$stage/$name/deploy/"; }
  tar -C "$stage" --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$time" -c "$name" | gzip -n >"$out/$name.tar.gz"
done
(cd "$out" && sha256sum -- *.tar.gz >SHA256SUMS)
echo "release: $(wc -l <"$out/SHA256SUMS") archives in $out"
