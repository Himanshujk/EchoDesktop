#!/usr/bin/env bash
# Bump the version, push it, build the signed update and publish the GitHub release.
#
#   scripts/release.sh [patch|minor|major] [--yes] [--dry-run]     (default: patch)
#
# Normally run as `make release` (BUMP=minor, YES=1). Needs a clean main that matches origin/main.
# Installed copies then see the new release and update themselves (Settings > About & Support).
set -euo pipefail
cd "$(dirname "$0")/.."

fail() { echo "release: $*" >&2; exit 1; }

bump=patch yes="" dry=""
for arg in "$@"; do
  case "$arg" in
    patch|minor|major) bump="$arg" ;;
    --yes) yes=1 ;;
    --dry-run) dry=1 ;;
    *) fail "unknown argument: $arg" ;;
  esac
done

# Name the repo outright: gh has no default repository in some shells and then fails (or, in a
# check like `gh release view`, looks like "no such release").
repo="$(jq -r .updates.github mygo.json)"
[ -n "$repo" ] && [ "$repo" != null ] || fail "updates.github is not set in mygo.json"
old="$(jq -r .version mygo.json)"
code="$(jq -r .versionCode mygo.json)"
[[ "$old" =~ ^([0-9]+)\.([0-9]+)\.([0-9]+)$ ]] || fail "version '$old' in mygo.json is not x.y.z"
major="${BASH_REMATCH[1]}" minor="${BASH_REMATCH[2]}" patch="${BASH_REMATCH[3]}"
case "$bump" in
  major) new="$((major + 1)).0.0" ;;
  minor) new="$major.$((minor + 1)).0" ;;
  patch) new="$major.$minor.$((patch + 1))" ;;
esac
newcode=$((code + 1)) # versionCode only has to grow
tag="v$new"

echo "Release $old ($code) -> $new ($newcode), tag $tag"
[ -z "$dry" ] || exit 0

[ "$(git rev-parse --abbrev-ref HEAD)" = main ] || fail "switch to main first"
git diff --quiet && git diff --cached --quiet || fail "commit or stash your changes first"
git fetch -q origin main
[ "$(git rev-parse HEAD)" = "$(git rev-parse origin/main)" ] || fail "main is not in sync with origin/main; pull or push first"
gh repo view "$repo" >/dev/null 2>&1 || fail "cannot reach $repo with gh; run gh auth status"
if gh release view "$tag" --repo "$repo" >/dev/null 2>&1; then fail "$tag already exists; nothing to do"; fi

if [ -z "$yes" ]; then
  read -r -p "Bump, push main, and publish $tag publicly? [y/N] " answer
  [ "$answer" = y ] || [ "$answer" = Y ] || fail "cancelled"
fi

# Edit in place with perl so the file keeps its formatting; only these four values change.
perl -pi -e "s/(\"version\": \")[^\"]*/\${1}$new/; s/(\"versionCode\": )\d+/\${1}$newcode/; s/(\"CFBundleVersion\": \")\d+/\${1}$newcode/; s/(\"CFBundleShortVersionString\": \")[^\"]*/\${1}$new/" mygo.json
[ "$(git diff --numstat mygo.json | cut -f1)" = 4 ] || { git checkout -q mygo.json; fail "unexpected changes to mygo.json"; }

git add mygo.json
git commit -q -m "chore(release): $new"
git push -q origin main
echo "Pushed chore(release): $new"

make mac-publish
gh release edit "$tag" --repo "$repo" --draft=false
echo "Published $tag: $(gh release view "$tag" --repo "$repo" --json url -q .url)"
