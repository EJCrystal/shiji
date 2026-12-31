#!/usr/bin/env bash
set -euo pipefail
umask 022

version=${1:?missing version}
arch=${2:?missing architecture}
dpkg --validate-version "$version"
if [[ $arch != "$(dpkg --print-architecture)" || $(./shiji --version) != "时记 $version" ]]; then
    echo "Expected a native shiji $version binary for $arch" >&2
    exit 1
fi

mkdir -p dist
work=$(mktemp -d dist/.deb-XXXXXXXX)
trap 'rm -r -- "$work"' EXIT
root=$work/debian/shiji
install -d "$root/DEBIAN"
install -m 644 packaging/debian/control "$work/debian/control"
install -Dm 755 shiji "$root/usr/bin/shiji"
install -Dm 644 packaging/debian/shiji.desktop "$root/usr/share/applications/shiji.desktop"
install -Dm 644 ui/icon.svg "$root/usr/share/icons/hicolor/scalable/apps/shiji.svg"
install -Dm 644 ui/icon.png "$root/usr/share/icons/hicolor/128x128/apps/shiji.png"
install -Dm 644 LICENSE "$root/usr/share/doc/shiji/copyright"
install -Dm 644 NOTICE "$root/usr/share/doc/shiji/NOTICE"

(
    cd "$work"
    cat > debian/changelog <<EOF
shiji ($version) unstable; urgency=medium

  * Shiji $version.

 -- $(sed -n 's/^Maintainer: //p' debian/control)  $(date -Ru)
EOF
    # Derive library names and minimum versions from the linked binary.
    dpkg-shlibdeps debian/shiji/usr/bin/shiji
    dpkg-gencontrol -Pdebian/shiji
    dpkg-deb --root-owner-group -Zxz --build debian/shiji .
)
mv "$work/shiji_${version}_${arch}.deb" dist/
