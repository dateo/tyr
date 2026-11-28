#!/usr/bin/env bash
# Renders the PNG files in docs/images/brand/ from their SVG masters with
# headless Chrome (or Chromium). Run after scripts/brand/logo.cjs.
#
#   scripts/brand/render.sh [chrome-binary]
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
dir="${root}/docs/images/brand"
chrome="${1:-$(command -v google-chrome || command -v chromium || command -v chromium-browser)}"
profile=$(mktemp -d)
trap 'rm -rf "$profile"' EXIT

shot() { # svg png width height [background]
	local page="${profile}/page.html"
	printf '<!doctype html><html><body style="margin:0;background:%s"><img src="file://%s" style="display:block;width:%spx;height:%spx"></body></html>' \
		"${5:-transparent}" "$1" "$3" "$4" >"$page"
	"$chrome" --headless=new --no-sandbox --disable-gpu --hide-scrollbars --user-data-dir="$profile/p" \
		--default-background-color=00000000 --window-size="$3,$4" --screenshot="$2" "file://${page}" >/dev/null 2>&1
	echo "  $(basename "$2") ${3}x${4}"
}
size() { python3 -c "import re,sys; m=re.search(r'viewBox=\"0 0 ([\d.]+) ([\d.]+)\"', open(sys.argv[1]).read()); print(m.group(1), m.group(2))" "$1"; }

shot "$dir/tyr-app-icon.svg" "$dir/tyr-app-icon-512.png" 512 512
shot "$dir/tyr-app-icon.svg" "$dir/tyr-app-icon-180.png" 180 180
shot "$dir/tyr-app-icon.svg" "$dir/tyr-favicon-32.png" 32 32
for v in light dark; do
	read -r w h < <(size "$dir/tyr-wordmark-by-dateo-$v.svg")
	H=$(python3 -c "print(round(1200*$h/$w))")
	shot "$dir/tyr-wordmark-by-dateo-$v.svg" "$dir/tyr-wordmark-by-dateo-$v.png" 1200 "$H"
done
# Social preview: the outlined master with the TUI's overview screen on the right.
page="${profile}/social.html"
cat >"$page" <<HTML
<!doctype html><html><body style="margin:0;width:1280px;height:640px;position:relative;overflow:hidden">
<img src="file://${dir}/tyr-social-preview.svg" style="position:absolute;inset:0;width:1280px;height:640px">
<img src="file://${root}/docs/images/tui/overview.png" style="position:absolute;left:640px;top:120px;width:560px;border-radius:10px;box-shadow:0 12px 32px rgba(0,0,0,.45)">
</body></html>
HTML
"$chrome" --headless=new --no-sandbox --disable-gpu --hide-scrollbars --user-data-dir="$profile/p" \
	--window-size=1280,640 --screenshot="$dir/tyr-social-preview.png" "file://${page}" >/dev/null 2>&1
echo "  tyr-social-preview.png 1280x640 (with docs/images/tui/overview.png)"
