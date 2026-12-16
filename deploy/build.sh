#!/usr/bin/env bash
# Build the app for the main EC2 host with native tools, including on Apple silicon.
# Only the release files in deploy/dist/backend are used as the Docker build context.
set -euo pipefail
# Release files must also be readable by the non-root containers.
umask 022
cd "$(dirname "$0")/.."
out="$PWD/deploy/dist/backend"
mkdir -p "$out/storage/app/public" "$out/storage/framework" "$out/storage/logs"
if [ -e "$out/storage/app/files" ] && ! rmdir "$out/storage/app/files"; then
  echo "Refusing to package legacy uploads in the backend image." >&2
  exit 1
fi

(
  cd apps/backend
  echo "Building backend for linux/amd64"
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$out/app" .
  npm ci --no-audit --no-fund
  npm run build
  test -s public/build/manifest.json
  # A local Vite server leaves a public/hot file that redirects assets to localhost.
  rsync -a --delete --delete-excluded --exclude=/hot --exclude='.env*' --exclude=.DS_Store public/ "$out/public/"
  # Existing outputs and rsync can preserve permissions from a private build.
  chmod 755 "$out/app"
  chmod -R a+rX "$out/public"
  cp Dockerfile "$out/Dockerfile"
)
bun run --cwd apps/web build
test -s apps/web/dist/privacy.html
