#!/usr/bin/env bash
set -euo pipefail

ARCH="${1:-$(uname -m)}"
if [[ "${ARCH}" == "x86_64" ]]; then
  ARCH="amd64"
fi
if [[ "${ARCH}" != "arm64" && "${ARCH}" != "amd64" ]]; then
  echo "Unsupported macOS arch: ${ARCH} (expected arm64 or amd64)" >&2
  exit 1
fi

APP_VERSION="${2:-v0.5.10}"
BUNDLE_VERSION="${APP_VERSION#v}"
BUNDLE_VERSION="${BUNDLE_VERSION%%-*}"
if [[ -z "${BUNDLE_VERSION}" ]]; then
  BUNDLE_VERSION="0.5.10"
fi

SINGBOX_VERSION="1.11.4"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
DIST_DIR="${ROOT_DIR}/dist"
WORK_DIR="${ROOT_DIR}/build/macos/.tmp-${ARCH}"
APP_DIR="${DIST_DIR}/ElevenBox.app"
CORE_CACHE_DIR="${ROOT_DIR}/build/macos/.core-cache"
CORE_BIN="${CORE_CACHE_DIR}/sing-box-${SINGBOX_VERSION}-darwin-${ARCH}"

cd "${ROOT_DIR}"

if [[ ! -f "frontend/dist/index.html" ]]; then
  echo "==> Building frontend..."
  (cd frontend && npm ci && npm run build)
fi

mkdir -p "${DIST_DIR}" "${WORK_DIR}" "${CORE_CACHE_DIR}"

if [[ ! -x "${CORE_BIN}" ]]; then
  TARBALL="sing-box-${SINGBOX_VERSION}-darwin-${ARCH}.tar.gz"
  URL="https://github.com/SagerNet/sing-box/releases/download/v${SINGBOX_VERSION}/${TARBALL}"
  echo "==> Downloading sing-box ${SINGBOX_VERSION} (darwin/${ARCH})..."
  curl -fsSL "${URL}" -o "${WORK_DIR}/${TARBALL}"
  tar -xzf "${WORK_DIR}/${TARBALL}" -C "${WORK_DIR}"
  cp "${WORK_DIR}/sing-box-${SINGBOX_VERSION}-darwin-${ARCH}/sing-box" "${CORE_BIN}"
  chmod 755 "${CORE_BIN}"
fi

echo "==> Generating macOS .icns icon..."
ICONSET_DIR="${WORK_DIR}/ElevenBox.iconset"
rm -rf "${ICONSET_DIR}"
mkdir -p "${ICONSET_DIR}"
SRC_ICON="${ROOT_DIR}/build/appicon-light.png"
sips -z 16 16     "${SRC_ICON}" --out "${ICONSET_DIR}/icon_16x16.png" >/dev/null
sips -z 32 32     "${SRC_ICON}" --out "${ICONSET_DIR}/icon_16x16@2x.png" >/dev/null
sips -z 32 32     "${SRC_ICON}" --out "${ICONSET_DIR}/icon_32x32.png" >/dev/null
sips -z 64 64     "${SRC_ICON}" --out "${ICONSET_DIR}/icon_32x32@2x.png" >/dev/null
sips -z 128 128   "${SRC_ICON}" --out "${ICONSET_DIR}/icon_128x128.png" >/dev/null
sips -z 256 256   "${SRC_ICON}" --out "${ICONSET_DIR}/icon_128x128@2x.png" >/dev/null
sips -z 256 256   "${SRC_ICON}" --out "${ICONSET_DIR}/icon_256x256.png" >/dev/null
sips -z 512 512   "${SRC_ICON}" --out "${ICONSET_DIR}/icon_256x256@2x.png" >/dev/null
sips -z 512 512   "${SRC_ICON}" --out "${ICONSET_DIR}/icon_512x512.png" >/dev/null
sips -z 1024 1024 "${SRC_ICON}" --out "${ICONSET_DIR}/icon_512x512@2x.png" >/dev/null
iconutil -c icns "${ICONSET_DIR}" -o "${WORK_DIR}/iconfile.icns"

echo "==> Building ElevenBox binary for darwin/${ARCH} (${APP_VERSION})..."
rm -rf "${APP_DIR}"
mkdir -p "${APP_DIR}/Contents/MacOS" "${APP_DIR}/Contents/Resources/core"

CLANG_ARCH="arm64"
if [[ "${ARCH}" == "amd64" ]]; then
  CLANG_ARCH="x86_64"
fi

codesign --force --sign - "${CORE_BIN}"
CORE_SHA256="$(shasum -a 256 "${CORE_BIN}" | cut -d ' ' -f 1)"

CGO_ENABLED=1 \
GOOS=darwin \
GOARCH="${ARCH}" \
CGO_CFLAGS="-mmacosx-version-min=11.0 -arch ${CLANG_ARCH}" \
CGO_LDFLAGS="-mmacosx-version-min=11.0 -arch ${CLANG_ARCH} -framework UniformTypeIdentifiers" \
go build \
  -tags desktop,production \
  -ldflags "-w -s -X elevenbox/internal/updater.CurrentVersion=${APP_VERSION} -X elevenbox/internal/helper.CoreSHA256=${CORE_SHA256}" \
  -o "${APP_DIR}/Contents/MacOS/ElevenBox" \
  .

chmod 755 "${APP_DIR}/Contents/MacOS/ElevenBox"
cp "${CORE_BIN}" "${APP_DIR}/Contents/Resources/core/sing-box"
chmod 755 "${APP_DIR}/Contents/Resources/core/sing-box"
cp "${WORK_DIR}/iconfile.icns" "${APP_DIR}/Contents/Resources/iconfile.icns"
sed "s/__VERSION__/${BUNDLE_VERSION}/g" "${ROOT_DIR}/build/darwin/Info.plist" > "${APP_DIR}/Contents/Info.plist"

echo "==> Ad-hoc signing ElevenBox.app..."
codesign --force --sign - "${APP_DIR}"
codesign --verify --deep --strict "${APP_DIR}"
test "$(shasum -a 256 "${APP_DIR}/Contents/Resources/core/sing-box" | cut -d ' ' -f 1)" = "${CORE_SHA256}"

ZIP_NAME="ElevenBox-macOS-${ARCH}.zip"
DMG_NAME="ElevenBox-macOS-${ARCH}.dmg"
SUM_NAME="SHA256SUMS-macos-${ARCH}.txt"

rm -f "${DIST_DIR}/${ZIP_NAME}" "${DIST_DIR}/${DMG_NAME}" "${DIST_DIR}/${SUM_NAME}"

echo "==> Packaging ${ZIP_NAME}..."
ditto -c -k --sequesterRsrc --keepParent "${APP_DIR}" "${DIST_DIR}/${ZIP_NAME}"

echo "==> Packaging ${DMG_NAME}..."
DMG_STAGE="${WORK_DIR}/dmg-stage"
rm -rf "${DMG_STAGE}"
mkdir -p "${DMG_STAGE}"
cp -R "${APP_DIR}" "${DMG_STAGE}/ElevenBox.app"
ln -s /Applications "${DMG_STAGE}/Applications"
sync
for attempt in 1 2 3 4 5; do
  if hdiutil create \
    -volname "ElevenBox" \
    -srcfolder "${DMG_STAGE}" \
    -nospotlight \
    -ov \
    -format UDZO \
    "${DIST_DIR}/${DMG_NAME}"; then
    break
  fi
  if [[ "${attempt}" -eq 5 ]]; then
    echo "Error: hdiutil create failed after 5 attempts." >&2
    exit 1
  fi
  sleep_sec=$((attempt * 3))
  echo "hdiutil create busy, retrying in ${sleep_sec}s..."
  sleep "${sleep_sec}"
done

(
  cd "${DIST_DIR}"
  shasum -a 256 "${DMG_NAME}" "${ZIP_NAME}" > "${SUM_NAME}"
)

rm -rf "${WORK_DIR}"
echo "==> Done: ${DIST_DIR}/${DMG_NAME} & ${DIST_DIR}/${ZIP_NAME}"
