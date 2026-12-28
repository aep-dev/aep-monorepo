#!/usr/bin/env bash
set -euo pipefail

if [ -n "${BUILD_WORKSPACE_DIRECTORY:-}" ]; then
  LIB_DIR="${BUILD_WORKSPACE_DIRECTORY}/aep-lib-ts"
  MCP_DIR="${BUILD_WORKSPACE_DIRECTORY}/aep-mcp-server"
else
  RUNFILES_ROOT="${TEST_SRCDIR}/${TEST_WORKSPACE:-_main}"
  WORK_ROOT="${TEST_TMPDIR}/workspace"
  rm -rf "${WORK_ROOT}"
  mkdir -p "${WORK_ROOT}"
  cp -rL "${RUNFILES_ROOT}/aep-lib-ts" "${WORK_ROOT}/aep-lib-ts"
  cp -rL "${RUNFILES_ROOT}/aep-mcp-server" "${WORK_ROOT}/aep-mcp-server"
  LIB_DIR="${WORK_ROOT}/aep-lib-ts"
  MCP_DIR="${WORK_ROOT}/aep-mcp-server"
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
npm test
