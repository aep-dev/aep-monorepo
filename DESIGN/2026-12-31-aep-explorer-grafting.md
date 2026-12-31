# History Grafting and Integration of `aep-explorer`

* **Date**: 2026-12-31
* **Status**: Completed

## 1. Overview

This document records the grafting of [`aep-explorer`](https://github.com/aep-dev/aep-explorer) into `aep-monorepo` while preserving its complete 65-commit Git history and line-by-line attribution.

---

## 2. Source Repository Metadata

* **Source Repository**: `https://github.com/aep-dev/aep-explorer` (branch `main`)
* **Target Monorepo Subdirectory**: `aep-explorer/`
* **Historical Commits Imported**: 65 commits (through `0843145`)
* **Package Name**: `@aep_dev/aep-explorer` (Apache-2.0 License preserved in `aep-explorer/LICENSE`)
* **Language/Framework**: TypeScript, Node.js 20+, React 18, Vite, Tailwind CSS, Vitest, ESLint, Prettier

---

## 3. Graft Methodology

The graft followed the procedure in [2026-08-16-repository-initialization-and-grafting.md](2026-08-16-repository-initialization-and-grafting.md):

1. Clone source repository:
   ```bash
   git clone --branch main --single-branch https://github.com/aep-dev/aep-explorer.git /tmp/aep-explorer-graft
   cd /tmp/aep-explorer-graft
   ```
2. Rewrite subdirectory paths:
   ```bash
   git-filter-repo --to-subdirectory-filter aep-explorer
   ```
3. Add temporary remote and merge:
   ```bash
   git remote add tmp-graft-aep-explorer /tmp/aep-explorer-graft
   git fetch --no-tags tmp-graft-aep-explorer
   git merge tmp-graft-aep-explorer/main --allow-unrelated-histories -m "graft: import aep-explorer with rewritten path history" --no-edit
   git remote remove tmp-graft-aep-explorer
   ```

---

## 4. Bazel Target Architecture

`aep-explorer` is excluded from Gazelle in the root `BUILD.bazel` and integrated into Bazel via [aep-explorer/BUILD.bazel](../aep-explorer/BUILD.bazel):
* `//aep-explorer:unit_test`: Runs `npm run lint`, `npx tsc --noEmit`, `npm test -- --run`, and `npm run build` via `sh_test`.
* `//aep-explorer:build`: Runs `npm run build` via `sh_binary`.
* `//aep-explorer:srcs`: Exports source and configuration filegroups.

`aep-explorer/node_modules` is added to `.bazelignore` so local npm installs do not interfere with Bazel package discovery.

---

## 5. CI/CD Workflows

* **[`.github/workflows/aep-explorer-ci.yml`](../.github/workflows/aep-explorer-ci.yml)**: Runs `bazel test //aep-explorer/...` on PRs and pushes modifying `aep-explorer/`.
* **[`.github/workflows/aep-explorer-release.yml`](../.github/workflows/aep-explorer-release.yml)**: Runs lint, type-check, tests, and build, derives the npm version from `aep-explorer/v*` tags, and publishes `@aep_dev/aep-explorer` to npm using OIDC trusted publishing.
* The standalone `aep-explorer/.github/workflows/` files were removed. Note that GitHub Pages deployment for `ui.aep.dev` (`publish.yaml`) was not migrated into `aep-monorepo` because `aep-monorepo` already uses GitHub Pages for `site-generator` (`aep.dev`).
