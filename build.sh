#!/bin/sh
set -eu
cd "$(dirname "$0")"
export GOCACHE="${GOCACHE:-${TMPDIR:-/tmp}/neteasekr-gocache}"
app="dist/NetEaseMusic KO.app"
mkdir -p "$app/Contents/MacOS"
cat > "$app/Contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>neteasekr</string>
<key>CFBundleIdentifier</key><string>local.neteasekr.launcher</string>
<key>CFBundleName</key><string>NetEaseMusic KO</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleVersion</key><string>10</string>
<key>CFBundleShortVersionString</key><string>0.7.2</string>
<key>LSUIElement</key><true/>
</dict></plist>
PLIST
go build -trimpath -ldflags="-s -w" -o "$app/Contents/MacOS/neteasekr" .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H=windowsgui" -o "dist/NetEaseMusic-KO.exe" .
mkdir -p "$app/Contents/Resources"
install -m 644 THIRD-PARTY-NOTICES.txt "$app/Contents/Resources/"
codesign --force -s - "$app"
codesign --verify --strict "$app"
# 기존 압축 파일에 남아 있는 항목이나 로컬 확장 속성을 포함하지 않는다.
mac="NetEaseMusic-KO-macOS-$(go env GOARCH).zip"
win="NetEaseMusic-KO-Windows-x64.zip"
zip -Xjq - dist/NetEaseMusic-KO.exe README.md THIRD-PARTY-NOTICES.txt > "dist/$win"
(
  cd dist
  zip -Xq - "NetEaseMusic KO.app/Contents/Info.plist" \
    "NetEaseMusic KO.app/Contents/MacOS/neteasekr" \
    "NetEaseMusic KO.app/Contents/Resources/THIRD-PARTY-NOTICES.txt" \
    "NetEaseMusic KO.app/Contents/_CodeSignature/CodeResources" > "$mac"
)
zip -Xjq "dist/$mac" README.md THIRD-PARTY-NOTICES.txt
(cd dist && shasum -a 256 "$mac" "$win" > SHA256SUMS.txt)
