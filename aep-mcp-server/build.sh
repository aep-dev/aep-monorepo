#!/usr/bin/env bash
set -euo pipefail

if [ -n "${BUILD_WORKSPACE_DIRECTORY:-}" ]; then
  LIB_DIR="${BUILD_WORKSPACE_DIRECTORY}/aep-lib-ts"
  MCP_DIR="${BUILD_WORKSPACE_DIRECTORY}/aep-mcp-server"
else
  MCP_DIR="$(cd "$(dirname "$0")" && pwd)"
  LIB_DIR="$(cd "${MCP_DIR}/../aep-lib-ts" && pwd)"
fi

(
  cd "${LIB_DIR}"
  if [ ! -d "node_modules" ]; then
    npm ci --silent
  fi
  npm run build
)

cd "${MCP_DIR}"
if [ ! -d "node_modules" ]; then
  npm ci --silent
fi

npm run build
