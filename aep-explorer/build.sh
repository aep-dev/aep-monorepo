#!/usr/bin/env bash
set -euo pipefail

if [ -n "${BUILD_WORKSPACE_DIRECTORY:-}" ]; then
  EXPLORER_DIR="${BUILD_WORKSPACE_DIRECTORY}/aep-explorer"
else
  EXPLORER_DIR="$(cd "$(dirname "$0")" && pwd)"
fi

cd "${EXPLORER_DIR}"
if [ ! -d "node_modules" ]; then
  npm ci --silent
fi

exec npm run build
