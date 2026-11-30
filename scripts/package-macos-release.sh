#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

if [ $# -ne 2 ]; then
  echo "usage: $0 <version like v1.2.3> <output dir>" >&2
  exit 1
fi

readonly version=$1
readonly output_dir=$2
readonly version_without_v=${version#v}
readonly app=build/bin/push-to-talk.app
readonly executable=$app/Contents/MacOS/push-to-talk
readonly frameworks=$app/Contents/Frameworks
readonly sherpa_module=github.com/k2-fsa/sherpa-onnx-go-macos
readonly libraries_the_app_links=(libsherpa-onnx-c-api.dylib libonnxruntime.dylib)

sherpa_dir=$(go list -m -f '{{.Dir}}' "$sherpa_module")
readonly sherpa_dir

sherpa_lib_dir_for_arch() {
  case "$1" in
    arm64) echo "$sherpa_dir/lib/aarch64-apple-darwin" ;;
    x86_64) echo "$sherpa_dir/lib/x86_64-apple-darwin" ;;
    *) echo "no sherpa-onnx libraries for architecture $1" >&2; exit 1 ;;
  esac
}

architecture_list=$(lipo -archs "$executable")
read -ra architectures <<< "$architecture_list"
echo "Bundling sherpa-onnx libraries for: ${architectures[*]}"

mkdir -p "$frameworks"
for library in "${libraries_the_app_links[@]}"; do
  slices=()
  for arch in "${architectures[@]}"; do
    slices+=("$(sherpa_lib_dir_for_arch "$arch")/$library")
  done
  rm -f "$frameworks/$library"
  lipo -create "${slices[@]}" -output "$frameworks/$library"
  chmod u+w "$frameworks/$library"
done

forget_build_machine_rpath_and_look_in_frameworks() {
  local slice=$1 arch=$2
  install_name_tool -delete_rpath "$(sherpa_lib_dir_for_arch "$arch")" "$slice"
  install_name_tool -add_rpath @executable_path/../Frameworks "$slice"
}

if [ ${#architectures[@]} -eq 1 ]; then
  forget_build_machine_rpath_and_look_in_frameworks "$executable" "${architectures[0]}"
else
  slice_dir=$(mktemp -d)
  thin_slices=()
  for arch in "${architectures[@]}"; do
    lipo "$executable" -thin "$arch" -output "$slice_dir/$arch"
    forget_build_machine_rpath_and_look_in_frameworks "$slice_dir/$arch" "$arch"
    thin_slices+=("$slice_dir/$arch")
  done
  lipo -create "${thin_slices[@]}" -output "$executable"
  rm -rf "$slice_dir"
fi

if otool -l "$executable" | grep -q "$sherpa_dir"; then
  echo "the executable still points at the Go module cache" >&2
  exit 1
fi

plutil -replace CFBundleShortVersionString -string "$version_without_v" "$app/Contents/Info.plist"
plutil -replace CFBundleVersion -string "$version_without_v" "$app/Contents/Info.plist"

codesign --force --sign - "$frameworks"/*.dylib
codesign --force --sign - "$app"
codesign --verify --strict "$app"

mkdir -p "$output_dir"
readonly archive="$output_dir/push-to-talk-$version-macos-universal.zip"
rm -f "$archive"
ditto -c -k --sequesterRsrc --keepParent "$app" "$archive"
echo "Packaged $archive"
