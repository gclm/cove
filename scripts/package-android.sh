#!/usr/bin/env bash
set -euo pipefail

# Build and package the Cove Android companion APK for GitHub Releases.
# Usage: ./scripts/package-android.sh <tag> [out_dir]
# Example: ./scripts/package-android.sh v0.2.0 dist

TAG="${1:-dev}"
OUT_DIR="${2:-dist}"

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ANDROID_DIR="${ROOT_DIR}/mobile/android"
OUT_ABS="${OUT_DIR}"
if [[ "${OUT_ABS}" != /* ]]; then
  OUT_ABS="${ROOT_DIR}/${OUT_ABS}"
fi
mkdir -p "${OUT_ABS}"

# Derive Android versionName (strip leading "android-v", "mobile-v", or "v") and
# monotonic integer versionCode from SemVer vMAJOR.MINOR.PATCH[-prerelease].
CLEAN_TAG="${TAG#android-}"
CLEAN_TAG="${CLEAN_TAG#mobile-}"
VERSION_NAME="${CLEAN_TAG#v}"
CORE_VER="${VERSION_NAME%%-*}"
VERSION_CODE=1
if [[ "${CORE_VER}" =~ ^([0-9]+)\.([0-9]+)\.([0-9]+)$ ]]; then
  MAJOR=$((10#${BASH_REMATCH[1]}))
  MINOR=$((10#${BASH_REMATCH[2]}))
  PATCH=$((10#${BASH_REMATCH[3]}))
  VERSION_CODE=$((MAJOR * 10000 + MINOR * 100 + PATCH))
  if (( VERSION_CODE < 1 )); then
    VERSION_CODE=1
  fi
fi

KEYSTORE_TMP=""
cleanup() {
  if [[ -n "${KEYSTORE_TMP}" && -f "${KEYSTORE_TMP}" ]]; then
    rm -f "${KEYSTORE_TMP}"
  fi
}
trap cleanup EXIT

if [[ -n "${ANDROID_KEYSTORE_BASE64:-}" ]]; then
  KEYSTORE_TMP="$(mktemp "${TMPDIR:-/tmp}/cove-release-keystore.XXXXXX.jks")"
  printf '%s' "${ANDROID_KEYSTORE_BASE64}" | base64 --decode > "${KEYSTORE_TMP}"
  export ANDROID_KEYSTORE_PATH="${KEYSTORE_TMP}"
  echo "Using configured Android release keystore for signing."
else
  unset ANDROID_KEYSTORE_PATH || true
  echo "No ANDROID_KEYSTORE_BASE64 set; falling back to debug signing so APK remains directly installable."
fi

echo "Building Cove Android ${TAG} (versionName=${VERSION_NAME}, versionCode=${VERSION_CODE})..."
(
  cd "${ANDROID_DIR}"
  chmod +x ./gradlew
  ./gradlew testDebugUnitTest assembleRelease \
    -PcoveVersionName="${VERSION_NAME}" \
    -PcoveVersionCode="${VERSION_CODE}" \
    --no-configuration-cache
)

APK_SRC="${ANDROID_DIR}/app/build/outputs/apk/release/app-release.apk"
if [[ ! -f "${APK_SRC}" ]]; then
  echo "Expected release APK not found at ${APK_SRC}" >&2
  exit 1
fi

APK_DST="${OUT_ABS}/Cove-${TAG}-android.apk"
cp "${APK_SRC}" "${APK_DST}"
ls -lh "${APK_DST}"
