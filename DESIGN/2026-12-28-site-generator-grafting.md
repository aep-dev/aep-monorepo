# History Grafting and Integration of `site-generator`

* **Date**: 2026-12-28
* **Status**: Completed

## 1. Overview

This document records the grafting of [`site-generator`](https://github.com/aep-dev/site-generator) into `aep-monorepo` while preserving its complete 89-commit Git history and line-by-line attribution.

---

## 2. Source Repository Metadata

* **Source Repository**: `https://github.com/aep-dev/site-generator` (branch `main`)
* **Target Monorepo Subdirectory**: `site-generator/`
* **Historical Commits Imported**: 89 commits (through `0dcf6ff`)
* **License**: Apache-2.0 License preserved in `site-generator/LICENSE`
* **Language/Framework**: TypeScript, Node.js 20+, Astro / Starlight, Tailwind CSS, Jest / ts-jest

---

## 3. Graft Methodology

The graft followed the procedure in [2026-08-16-repository-initialization-and-grafting.md](2026-08-16-repository-initialization-and-grafting.md):

1. Clone source repository:
   ```bash
   git clone --branch main --single-branch https://github.com/aep-dev/site-generator.git /tmp/site-generator-graft
   cd /tmp/site-generator-graft
   ```
2. Rewrite subdirectory paths:
   ```bash
   git-filter-repo --to-subdirectory-filter site-generator
   ```
3. Add temporary remote and merge:
   ```bash
   git remote add tmp-graft-site-generator /tmp/site-generator-graft
   git fetch tmp-graft-site-generator
   git merge tmp-graft-site-generator/main --allow-unrelated-histories -m "graft: import site-generator with rewritten path history" --no-edit
   git remote remove tmp-graft-site-generator
   ```

---

## 4. Bazel Target Architecture

`site-generator` is excluded from Gazelle in the root `BUILD.bazel` and integrated into Bazel via [site-generator/BUILD.bazel](../site-generator/BUILD.bazel):
* `//site-generator:unit_test`: Runs `npm run prettier:check` and `npm test` (Jest unit tests) via `sh_test`.
* `//site-generator:build`: Runs `./scripts/build.sh` (generates static pages and builds the Astro site) via `sh_binary`.
* `//site-generator:srcs`: Exports source and configuration filegroups.

---

## 5. CI/CD Workflows

* **[`.github/workflows/site-generator-ci.yml`](../.github/workflows/site-generator-ci.yml)**: Runs `bazel test //site-generator/...` and verifies the full Astro site build (`./scripts/build.sh`) on PRs and pushes modifying `site-generator/` or `api-linter/docs/`.
* **[`.github/workflows/site-generator-publish.yml`](../.github/workflows/site-generator-publish.yml)**: Builds the static site (`site-generator/scripts/build.sh`, using the in-repo `api-linter/`) and deploys `site-generator/dist` to GitHub Pages on pushes to `main`, `repository_dispatch` (`publish-event`), or `workflow_dispatch`.
* Legacy standalone workflows under `site-generator/.github/workflows/` were removed.
