# Contributing

## Prerequisites

- [Node.js](https://nodejs.org/) (v20+) and npm

## Local Development Quickstart

```bash
# Point to the content repositories (api-linter is auto-detected from ../api-linter)
export AEP_LOCATION="../aeps"
export AEP_COMPONENTS_LOC="../aep-components"
export AEP_OPENAPI_LINTER_LOC="../aep-openapi-linter"
export AEP_EDITION_2026="../aeps-2026"

npm install
npm run dev
```

Or run `./scripts/serve.sh` if the repositories are checked out in sibling
directories.
