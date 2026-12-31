#!/usr/bin/env bash
set -euo pipefail
set -x

export SG_DIRECTOR="${PWD}"
export AEP_LOCATION="${AEP_LOCATION:-/tmp/aeps}"
if [ -z "${AEP_LINTER_LOC:-}" ]; then
    if [ -d "${SG_DIRECTOR}/../api-linter/docs/rules" ]; then
        export AEP_LINTER_LOC="$(cd "${SG_DIRECTOR}/../api-linter" && pwd)"
    else
        export AEP_LINTER_LOC="/tmp/api-linter"
    fi
fi
export AEP_OPENAPI_LINTER_LOC="${AEP_OPENAPI_LINTER_LOC:-/tmp/aep-openapi-linter}"
export AEP_COMPONENTS_LOC="${AEP_COMPONENTS_LOC:-/tmp/aep-components}"
export AEP_EDITION_2026="${AEP_EDITION_2026:-/tmp/aeps-2026}"

if [ ! -d "${AEP_LOCATION}" ]; then
    git clone --depth 1 https://github.com/aep-dev/aeps.git "${AEP_LOCATION}"
fi

if [ ! -d "${AEP_LINTER_LOC}" ]; then
    git clone --depth 1 https://github.com/aep-dev/api-linter.git "${AEP_LINTER_LOC}"
fi

if [ ! -d "${AEP_OPENAPI_LINTER_LOC}" ]; then
    git clone --depth 1 https://github.com/aep-dev/aep-openapi-linter.git "${AEP_OPENAPI_LINTER_LOC}"
fi

if [ ! -d "${AEP_COMPONENTS_LOC}" ]; then
    git clone --depth 1 https://github.com/aep-dev/aep-components.git "${AEP_COMPONENTS_LOC}"
fi

if [ ! -d "${AEP_EDITION_2026}" ]; then
    git clone --depth 1 --single-branch --branch aep-2026 https://github.com/aep-dev/aeps.git "${AEP_EDITION_2026}"
fi

npm ci
npm run build
