# History Grafting and Integration of `aep-openapi-linter`

* **Date**: 2026-12-05
* **Status**: Completed

## 1. Overview

This document records the grafting of [`aep-openapi-linter`](https://github.com/aep-dev/aep-openapi-linter) into `aep-monorepo` while preserving all 226 historical Git commits and line-by-line attribution.

---

## 2. Source Repository Metadata

* **Source Repository**: `https://github.com/aep-dev/aep-openapi-linter` (branch `main`)
* **Target Monorepo Subdirectory**: `aep-openapi-linter/`
* **Historical Commits Imported**: 226 commits (through `ee6c4b4`)
* **Package Name**: `@aep_dev/aep-openapi-linter` (MIT License preserved in `aep-openapi-linter/LICENSE`)
* **Language/Framework**: JavaScript, Node.js 18+, Spectral, Jest, ESLint, Prettier

---

## 3. Graft Methodology

The graft followed the procedure in [2026-08-16-repository-initialization-and-grafting.md](2026-08-16-repository-initialization-and-grafting.md):

1. Clone source repository:
   ```bash
   git clone --branch main --single-branch https://github.com/aep-dev/aep-openapi-linter.git /tmp/aep-openapi-linter-graft
   cd /tmp/aep-openapi-linter-graft
   ```
2. Rewrite subdirectory paths:
   ```bash
   git-filter-repo --to-subdirectory-filter aep-openapi-linter
   ```
3. Add temporary remote and merge:
   ```bash
   git remote add tmp-graft-openapi-linter /tmp/aep-openapi-linter-graft
   git fetch tmp-graft-openapi-linter
   git merge tmp-graft-openapi-linter/main --allow-unrelated-histories -m "graft: import aep-openapi-linter with rewritten path history" --no-edit
   git remote remove tmp-graft-openapi-linter
   ```

---

## 4. Bazel Target Architecture

`aep-openapi-linter` is excluded from Gazelle in the root `BUILD.bazel` and integrated into Bazel via [aep-openapi-linter/BUILD.bazel](../aep-openapi-linter/BUILD.bazel):
* `//aep-openapi-linter:linter_test`: Runs `npm test` (Jest with coverage) and `npm run lint` (Prettier + ESLint) via `sh_test`.
* `//aep-openapi-linter:srcs`: Exports ruleset, function, test, and configuration filegroups.

---

## 5. CI/CD Workflows

* **[`.github/workflows/aep-openapi-linter-ci.yml`](../.github/workflows/aep-openapi-linter-ci.yml)**: Runs `bazel test //aep-openapi-linter/...` on PRs and pushes modifying `aep-openapi-linter/`.
* **[`.github/workflows/aep-openapi-linter-release.yml`](../.github/workflows/aep-openapi-linter-release.yml)**: Tests, lints, and publishes `@aep_dev/aep-openapi-linter` to npm upon pushing `aep-openapi-linter/v*` tags.
* **[`.github/workflows/aepbase-ci.yml`](../.github/workflows/aepbase-ci.yml)**: Updated to lint `aepbase`'s generated OpenAPI spec using the in-repo `aep-openapi-linter/spectral.yaml`.
