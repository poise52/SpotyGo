#!/bin/sh
set -eu

for contents in .wails/build/*/darwin-*/artifacts/*.app/Contents; do
	[ -f "$contents/Resources/Assets.car" ] || continue
	plutil -remove CFBundleIconName "$contents/Info.plist"
	rm "$contents/Resources/Assets.car"
done
