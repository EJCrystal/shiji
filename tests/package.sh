#!/usr/bin/env bash
set -euo pipefail

version=${1:?missing version}
arch=${2:?missing architecture}
deb=dist/shiji_${version}_${arch}.deb
root=$(mktemp -d)
trap 'rm -r -- "$root"' EXIT

[[ $(dpkg-deb -f "$deb" Package) == shiji ]]
[[ $(dpkg-deb -f "$deb" Version) == "$version" ]]
[[ $(dpkg-deb -f "$deb" Architecture) == "$arch" ]]
depends=$(dpkg-deb -f "$deb" Depends)
for library in libgtk-3-0 libwebkit2gtk-4.1-0 libayatana-appindicator3-1 libnotify4; do
    [[ $depends == *"$library"* ]]
done

dpkg-deb -x "$deb" "$root"
cmp shiji "$root/usr/bin/shiji"
[[ $("$root/usr/bin/shiji" --version) == "时记 $version" ]]
entry=$root/usr/share/applications/shiji.desktop
desktop-file-validate "$entry"
grep -Fxq 'Exec=/usr/bin/shiji' "$entry"
grep -Fxq 'Exec=/usr/bin/shiji --add' "$entry"
grep -Fxq 'Icon=shiji' "$entry"
cmp ui/icon.svg "$root/usr/share/icons/hicolor/scalable/apps/shiji.svg"
cmp ui/icon.png "$root/usr/share/icons/hicolor/128x128/apps/shiji.png"
cmp LICENSE "$root/usr/share/doc/shiji/copyright"
cmp NOTICE "$root/usr/share/doc/shiji/NOTICE"
echo "$deb OK"
