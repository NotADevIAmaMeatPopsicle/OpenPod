#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
APP_MAIN="$SCRIPT_DIR/app/src/main"
ANDROID_SDK="${ANDROID_SDK_ROOT:-/opt/android-sdk}"
BUILD_TOOLS="${BUILD_TOOLS:-$ANDROID_SDK/build-tools/35.0.0}"
PLATFORM_JAR="${PLATFORM_JAR:-$ANDROID_SDK/platforms/android-35/android.jar}"
OUT_APK="${OPENPOD_OUT_APK:-/tmp/openpod-android-build/openpod-tv.apk}"
KEYSTORE="${OPENPOD_KEYSTORE:-$ANDROID_SDK/openpod-dev.keystore}"
WORK_DIR="${OPENPOD_BUILD_WORK:-/tmp/openpod-android-build}"

mkdir -p "$WORK_DIR" "$(dirname "$OUT_APK")"
rm -rf "$WORK_DIR/res" "$WORK_DIR/gen" "$WORK_DIR/cls" "$WORK_DIR/dex" "$WORK_DIR/pkg"
mkdir -p "$WORK_DIR/res" "$WORK_DIR/gen" "$WORK_DIR/cls" "$WORK_DIR/dex" "$WORK_DIR/pkg/lib/arm64-v8a"

echo "[1/6] Running go vet and compiling static arm64 libopenpod.so..."
(
  cd "$REPO_ROOT"
  go vet ./...
  CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o "$WORK_DIR/pkg/lib/arm64-v8a/libopenpod.so" .
)

echo "[2/6] Compiling and linking Android resources with aapt2..."
"$BUILD_TOOLS/aapt2" compile --dir "$APP_MAIN/res" -o "$WORK_DIR/res/compiled.zip"
"$BUILD_TOOLS/aapt2" link \
  -o "$WORK_DIR/res/unaligned.apk" \
  --manifest "$APP_MAIN/AndroidManifest.xml" \
  -I "$PLATFORM_JAR" \
  --java "$WORK_DIR/gen" \
  --auto-add-overlay \
  "$WORK_DIR/res/compiled.zip"

echo "[3/6] Compiling Java 17 sources..."
JAVA_SRCS=()
while IFS= read -r -d '' f; do JAVA_SRCS+=("$f"); done < <(find "$WORK_DIR/gen" "$APP_MAIN/java" -name "*.java" -print0)
javac --release 17 -encoding UTF-8 -classpath "$PLATFORM_JAR" -d "$WORK_DIR/cls" "${JAVA_SRCS[@]}"

echo "[4/6] Dexing bytecode with d8..."
CLS_FILES=()
while IFS= read -r -d '' f; do CLS_FILES+=("$f"); done < <(find "$WORK_DIR/cls" -name "*.class" -print0)
"$BUILD_TOOLS/d8" --min-api 33 --lib "$PLATFORM_JAR" --output "$WORK_DIR/dex" "${CLS_FILES[@]}"

echo "[5/6] Packaging and aligning APK..."
python3 - "$WORK_DIR/res/unaligned.apk" "$WORK_DIR/dex/classes.dex" "$WORK_DIR/pkg/lib/arm64-v8a/libopenpod.so" "$WORK_DIR/packaged.apk" <<'PY'
import shutil, sys, zipfile

base_apk, dex_path, so_path, out_apk = sys.argv[1:5]
shutil.copyfile(base_apk, out_apk)
with zipfile.ZipFile(out_apk, "a") as zf:
    zf.write(dex_path, "classes.dex", compress_type=zipfile.ZIP_DEFLATED)
    zf.write(so_path, "lib/arm64-v8a/libopenpod.so", compress_type=zipfile.ZIP_STORED)
PY

"$BUILD_TOOLS/zipalign" -f -p 4 "$WORK_DIR/packaged.apk" "$WORK_DIR/aligned.apk"

echo "[6/6] Signing and verifying APK..."
if [ ! -f "$KEYSTORE" ]; then
  keytool -genkeypair -v -keystore "$KEYSTORE" -alias openpod \
    -keyalg RSA -keysize 2048 -validity 3650 \
    -storepass openpod -keypass openpod \
    -dname "CN=OpenPod Local, O=OpenPod, C=US"
fi

"$BUILD_TOOLS/apksigner" sign \
  --ks "$KEYSTORE" --ks-key-alias openpod \
  --ks-pass pass:openpod --key-pass pass:openpod \
  --out "$OUT_APK" "$WORK_DIR/aligned.apk"

"$BUILD_TOOLS/apksigner" verify --verbose "$OUT_APK" | head -n 12
ls -lh "$OUT_APK"
