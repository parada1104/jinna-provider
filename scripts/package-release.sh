#!/usr/bin/env bash
# Build deterministic jinna release archives for the supported first-release targets.
# Usage: package-release.sh [output-dir] [version] [commit] [build-date] [source-date-epoch]
set -Eeuo pipefail

if (($# > 5)); then
  printf 'usage: %s [output-dir] [version] [commit] [build-date] [source-date-epoch]\n' "$0" >&2
  exit 2
fi

output_dir=${1:-dist}
version=${2:-${VERSION:-}}
commit=${3:-${COMMIT:-}}
build_date=${4:-${BUILD_DATE:-}}
source_epoch=${5:-${SOURCE_DATE_EPOCH:-}}

if [[ -z "$version" ]]; then
  printf '%s\n' 'version is required (pass it as the second argument or VERSION)' >&2
  exit 2
fi
if [[ ! "$version" =~ ^[0-9A-Za-z][0-9A-Za-z._+-]*$ ]]; then
  printf 'invalid release version: %s\n' "$version" >&2
  exit 2
fi

commit=${commit:-$(git rev-parse HEAD)}
if [[ ! "$commit" =~ ^[0-9a-fA-F]{7,64}$ ]]; then
  printf 'invalid source commit: %s\n' "$commit" >&2
  exit 2
fi

build_date=${build_date:-$(git show -s --format=%cI "$commit")}
source_epoch=${source_epoch:-$(git show -s --format=%ct "$commit")}
if [[ ! "$source_epoch" =~ ^[0-9]+$ ]]; then
  printf 'invalid source date epoch: %s\n' "$source_epoch" >&2
  exit 2
fi
# The metadata is emitted as JSON, so reject values that could escape its string.
backslash=$'\\'
if [[ "$build_date" == *$'\n'* || "$build_date" == *$'\r'* || "$build_date" == *'"'* || "$build_date" == *"$backslash"* ]]; then
  printf '%s\n' 'build date contains an unsupported JSON character' >&2
  exit 2
fi

if [[ "$output_dir" == "." || "$output_dir" == "/" ]]; then
  printf 'refusing unsafe output directory: %s\n' "$output_dir" >&2
  exit 2
fi

for command in go git tar gzip zip sha256sum; do
  if ! command -v "$command" >/dev/null 2>&1; then
    printf 'required command not found: %s\n' "$command" >&2
    exit 2
  fi
done

root=$(git rev-parse --show-toplevel)
cd "$root"
module='github.com/parada1104/jinna-provider/cmd/jinna/version'

parent=$(dirname -- "$output_dir")
base=$(basename -- "$output_dir")
mkdir -p -- "$parent"
tmp=$(mktemp -d "$parent/.${base}.tmp.XXXXXX")
tmp=$(cd "$tmp" && pwd)
cleanup() {
  rm -rf -- "$tmp"
}
trap cleanup EXIT
stage="$tmp/stage"
artifacts="$tmp/artifacts"
mkdir -p "$stage" "$artifacts"

# Keep this list as the release contract. Every target is built and checked
# before the final directory is swapped into place.
targets=(
  'linux amd64 tar.gz'
  'linux arm64 tar.gz'
  'darwin amd64 tar.gz'
  'darwin arm64 tar.gz'
  'windows amd64 zip'
)
archives=()

set_file_mtime() {
  local file=$1
  if touch -d "@$source_epoch" "$file" 2>/dev/null; then
    return
  fi
  # BSD touch fallback for local macOS use; CI uses GNU touch.
  touch -t "$(date -u -r "$source_epoch" +%Y%m%d%H%M.%S)" "$file"
}

for target in "${targets[@]}"; do
  read -r goos goarch format <<<"$target"
  name="jinna_${version}_${goos}_${goarch}"
  binary='jinna'
  if [[ "$goos" == 'windows' ]]; then
    binary='jinna.exe'
  fi
  target_stage="$stage/$name"
  mkdir -p "$target_stage/docs"

  GOOS="$goos" GOARCH="$goarch" CGO_ENABLED=0 \
    go build -trimpath -buildvcs=false \
    -ldflags "-s -w -buildid= -X ${module}.Version=${version} -X ${module}.Commit=${commit} -X ${module}.BuildDate=${build_date}" \
    -o "$target_stage/$binary" ./cmd/jinna
  [[ -s "$target_stage/$binary" ]] || {
    printf 'missing build output for %s/%s\n' "$goos" "$goarch" >&2
    exit 1
  }

  cp -- LICENSE THIRD_PARTY_NOTICES.md README.md "$target_stage/"
  cp -- docs/mcp.md docs/migration.md docs/operations.md "$target_stage/docs/"
  while IFS= read -r -d '' file; do
    set_file_mtime "$file"
  done < <(find "$target_stage" -type f -print0)

  if [[ "$format" == 'tar.gz' ]]; then
    archive="$name.tar.gz"
    tar_file="$tmp/$name.tar"
    if tar --version 2>/dev/null | grep -q 'GNU tar'; then
      tar --sort=name --mtime="@$source_epoch" --owner=0 --group=0 --numeric-owner \
        -C "$stage" -cf "$tar_file" "$name"
    else
      # BSD tar has no --sort/--owner flags. Files are already normalized and
      # supplied in byte-sorted order; COPYFILE_DISABLE avoids macOS metadata.
      (
        cd "$stage"
        COPYFILE_DISABLE=1 find "$name" -type f -print | LC_ALL=C sort |
          COPYFILE_DISABLE=1 tar --format=ustar --uid=0 --gid=0 -cf "$tar_file" -T -
      )
    fi
    # gzip -n removes the timestamp and original filename from its header.
    gzip -n -c "$tar_file" >"$artifacts/$archive"
    rm -f "$tar_file"
  else
    archive="$name.zip"
    (
      cd "$stage"
      find "$name" -type f -print | LC_ALL=C sort | zip -X -q "$tmp/artifacts/$archive" -@
    )
  fi
  [[ -s "$artifacts/$archive" ]] || {
    printf 'missing archive for %s/%s\n' "$goos" "$goarch" >&2
    exit 1
  }
  archives+=("$archive")
done

# Generate and validate the manifest before any output becomes visible.
(
  cd "$artifacts"
  sha256sum -- "${archives[@]}" | LC_ALL=C sort >SHA256SUMS
)
[[ $(wc -l <"$artifacts/SHA256SUMS") -eq ${#targets[@]} ]] || {
  printf '%s\n' 'checksum manifest does not contain every target' >&2
  exit 1
}
for archive in "${archives[@]}"; do
  [[ -s "$artifacts/$archive" ]] || {
    printf 'checksum target is missing: %s\n' "$archive" >&2
    exit 1
  }
  grep -Fq "  $archive" "$artifacts/SHA256SUMS" || {
    printf 'checksum entry is missing: %s\n' "$archive" >&2
    exit 1
  }
done
(
  cd "$artifacts"
  sha256sum --check SHA256SUMS >/dev/null
)

{
  printf '{\n  "version": "%s",\n  "commit": "%s",\n  "buildDate": "%s",\n  "sourceDateEpoch": %s,\n  "artifacts": [\n' "$version" "$commit" "$build_date" "$source_epoch"
  for index in "${!archives[@]}"; do
    comma=','
    if ((index == ${#archives[@]} - 1)); then comma=''; fi
    printf '    "%s"%s\n' "${archives[$index]}" "$comma"
  done
  printf '  ]\n}\n'
} >"$artifacts/RELEASE.json"

# GNU mv -T is an atomic directory replacement on the runner's filesystem.
# Keep a fallback for BSD mv; it still publishes only after every check above.
if mv -T -- "$artifacts" "$output_dir" 2>/dev/null; then
  :
else
  rm -rf -- "$output_dir"
  mv -- "$artifacts" "$output_dir"
fi
trap - EXIT
rm -rf -- "$tmp"
printf 'release package ready: %s\n' "$output_dir"
