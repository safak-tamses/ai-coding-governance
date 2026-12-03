#!/bin/sh
# Builds the IntelliJ plugin zip without Gradle, compiling against a local IntelliJ installation.
#   sh intellij/build.sh [path-to-IntelliJ.app-or-install-dir]
# Run `npm run build` first (it produces dist/webui.html, the shared UI).
set -e
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/.." && pwd)
VERSION=$(sed -n 's:.*<version>\(.*\)</version>.*:\1:p' "$HERE/src/main/resources/META-INF/plugin.xml" | head -1)
IDE="${1:-${IDEA_HOME:-}}"
if [ -z "$IDE" ]; then
  for c in "/Applications/IntelliJ IDEA Ultimate.app" "/Applications/IntelliJ IDEA.app" "/Applications/IntelliJ IDEA CE.app" "/opt/idea" "$HOME/idea"; do
    [ -d "$c" ] && IDE="$c" && break
  done
fi
[ -d "$IDE/Contents/lib" ] && LIB="$IDE/Contents/lib" || LIB="$IDE/lib"
[ -d "$LIB" ] || { echo "IntelliJ lib folder not found; pass the IntelliJ install path."; exit 1; }
[ -f "$ROOT/dist/webui.html" ] || { echo "dist/webui.html missing; run npm run build first."; exit 1; }

OUT="$HERE/build"
rm -rf "$OUT"; mkdir -p "$OUT/classes/webui" "$OUT/dist/ai-rulebook/lib"
CP=$(find "$LIB" -maxdepth 1 -name '*.jar' | tr '\n' ':')
# Bytecode 17 so the plugin also runs on IntelliJ 2023.3+ (JBR 17).
javac -nowarn -source 17 -target 17 -encoding UTF-8 -cp "$CP" -d "$OUT/classes" $(find "$HERE/src/main/java" -name '*.java') 2>&1 | grep -v "bootstrap class path\|^1 warning\|^warning: \[options\]" || true
cp -R "$HERE/src/main/resources/." "$OUT/classes/"
cp "$ROOT/dist/webui.html" "$OUT/classes/webui/index.html"
(cd "$OUT/classes" && jar cf "$OUT/dist/ai-rulebook/lib/ai-rulebook-$VERSION.jar" .)
(cd "$OUT/dist" && rm -f "$ROOT/ai-rulebook-intellij-$VERSION.zip" && zip -qr "$ROOT/ai-rulebook-intellij-$VERSION.zip" ai-rulebook)
echo "Built $ROOT/ai-rulebook-intellij-$VERSION.zip"
