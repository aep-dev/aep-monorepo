#!/usr/bin/env bash
set -euo pipefail

if [ -n "${BUILD_WORKSPACE_DIRECTORY:-}" ]; then
  cd "${BUILD_WORKSPACE_DIRECTORY}/aep-mcp-server"
else
  cd "$(cd "$(dirname "$0")" && pwd)"
fi

if [ ! -d "node_modules" ]; then
  npm ci --silent
fi

npm run build
