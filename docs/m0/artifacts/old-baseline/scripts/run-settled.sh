#!/bin/bash
set -u
BASE=/tmp/kart-old-baseline
W=$BASE/settled/cold-fresh-work
rm -rf "$W" "$BASE/settled/cold-fresh" "$BASE/settled/hot-after-cold"
mkdir -p "$W"
/usr/bin/ditto "$BASE/app/KART.app" "$W/KART.app"
codesign --force --deep --sign - --entitlements "$BASE/entitlements.plist" "$W/KART.app" || exit 1
mkdir -p "$W/profile" "$W/home" "$W/tmp"
python3 "$BASE/scripts/settled-check.py" --label cold-default-fresh --app "$W/KART.app" --profile "$W/profile" --home "$W/home" --tmp "$W/tmp" --out "$BASE/settled/cold-fresh" --times 15,30
python3 "$BASE/scripts/settled-check.py" --label hot-default-after-cold --app "$W/KART.app" --profile "$W/profile" --home "$W/home" --tmp "$W/tmp" --out "$BASE/settled/hot-after-cold" --times 15,30
