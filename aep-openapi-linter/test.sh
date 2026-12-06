#!/usr/bin/env bash
set -euo pipefail

if [ -n "${BUILD_WORKSPACE_DIRECTORY:-}" ]; then
  cd "${BUILD_WORKSPACE_DIRECTORY}/aep-openapi-linter"
else
  SRC_DIR="${TEST_SRCDIR}/${TEST_WORKSPACE:-_main}/aep-openapi-linter"
  WORK_DIR="${TEST_TMPDIR}/aep-openapi-linter"
  rm -rf "${WORK_DIR}"
  cp -rL "${SRC_DIR}" "${WORK_DIR}"
  cd "${WORK_DIR}"
fi

if [ ! -d "node_modules" ]; then
  npm ci --silent
fi

npm run lint
npm test
