#!/usr/bin/env bash
# Development script to serve the site with sibling/monorepo content repositories.
set -euo pipefail

export AEP_LINTER_LOC="${AEP_LINTER_LOC:-../api-linter}"
export AEP_LOCATION="${AEP_LOCATION:-../aeps}"
export AEP_COMPONENTS_LOC="${AEP_COMPONENTS_LOC:-../aep-components}"
export AEP_OPENAPI_LINTER_LOC="${AEP_OPENAPI_LINTER_LOC:-../aep-openapi-linter}"
export AEP_EDITION_2026="${AEP_EDITION_2026:-../aeps-2026}"

npm run dev