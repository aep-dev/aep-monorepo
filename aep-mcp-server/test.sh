#!/usr/bin/env bash
set -euo pipefail

if [ -n "${BUILD_WORKSPACE_DIRECTORY:-}" ]; then
  cd "${BUILD_WORKSPACE_DIRECTORY}/aep-mcp-server"
else
  SRC_DIR="${TEST_SRCDIR}/${TEST_WORKSPACE:-_main}/aep-mcp-server"
  WORK_DIR="${TEST_TMPDIR}/aep-mcp-server"
  rm -rf "${WORK_DIR}"
  cp -rL "${SRC_DIR}" "${WORK_DIR}"
  cd "${WORK_DIR}"
fi

if [ ! -d "node_modules" ]; then
  npm ci --silent
fi

npm run build
npm test
