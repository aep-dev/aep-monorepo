#!/usr/bin/env bash
set -euo pipefail

if [ -n "${BUILD_WORKSPACE_DIRECTORY:-}" ]; then
  EXPLORER_DIR="${BUILD_WORKSPACE_DIRECTORY}/aep-explorer"
else
  RUNFILES_ROOT="${TEST_SRCDIR}/${TEST_WORKSPACE:-_main}"
  WORK_ROOT="${TEST_TMPDIR}/workspace"
  rm -rf "${WORK_ROOT}"
  mkdir -p "${WORK_ROOT}"
  cp -rL "${RUNFILES_ROOT}/aep-explorer" "${WORK_ROOT}/aep-explorer"
  EXPLORER_DIR="${WORK_ROOT}/aep-explorer"
fi

cd "${EXPLORER_DIR}"
if [ ! -d "node_modules" ]; then
  npm ci --silent
fi

npm run lint
npx tsc --noEmit
npm test -- --run
npm run build
