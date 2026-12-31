#!/usr/bin/env bash
set -euo pipefail

if [ -n "${BUILD_WORKSPACE_DIRECTORY:-}" ]; then
  SG_DIR="${BUILD_WORKSPACE_DIRECTORY}/site-generator"
else
  SG_DIR="$(cd "$(dirname "$0")" && pwd)"
fi

cd "${SG_DIR}"
exec ./scripts/build.sh
