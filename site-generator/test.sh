#!/usr/bin/env bash
set -euo pipefail

if [ -n "${BUILD_WORKSPACE_DIRECTORY:-}" ]; then
  SG_DIR="${BUILD_WORKSPACE_DIRECTORY}/site-generator"
else
  RUNFILES_ROOT="${TEST_SRCDIR}/${TEST_WORKSPACE:-_main}"
  WORK_ROOT="${TEST_TMPDIR}/workspace"
  rm -rf "${WORK_ROOT}"
  mkdir -p "${WORK_ROOT}"
  cp -rL "${RUNFILES_ROOT}/site-generator" "${WORK_ROOT}/site-generator"
  SG_DIR="${WORK_ROOT}/site-generator"
fi

cd "${SG_DIR}"
if [ ! -d "node_modules" ]; then
  npm ci --silent
fi

npm run prettier:check
npm test
