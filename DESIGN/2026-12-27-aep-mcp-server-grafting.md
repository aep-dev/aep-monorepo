# History Grafting and Integration of `aep-mcp-server`

* **Date**: 2026-12-27
* **Status**: Completed

## 1. Overview

This document records the grafting of [`aep-mcp-server`](https://github.com/aep-dev/aep-mcp-server) into `aep-monorepo` while preserving its complete 31-commit Git history and line-by-line attribution.

---

## 2. Source Repository Metadata

* **Source Repository**: `https://github.com/aep-dev/aep-mcp-server` (branch `main`)
* **Target Monorepo Subdirectory**: `aep-mcp-server/`
* **Historical Commits Imported**: 31 commits (through `7b61efe`)
* **Package Name**: `aep-mcp-server` (Apache-2.0 License preserved in `aep-mcp-server/LICENSE`)
* **Language/Framework**: TypeScript, Node.js 20+, Model Context Protocol SDK, Jest / ts-jest

---

## 3. Graft Methodology

The graft followed the procedure in [2026-08-16-repository-initialization-and-grafting.md](2026-08-16-repository-initialization-and-grafting.md):

1. Clone source repository:
   ```bash
   git clone --branch main --single-branch https://github.com/aep-dev/aep-mcp-server.git /tmp/aep-mcp-server-graft
   cd /tmp/aep-mcp-server-graft
   ```
2. Rewrite subdirectory paths:
   ```bash
   git-filter-repo --to-subdirectory-filter aep-mcp-server
   ```
3. Add temporary remote and merge:
   ```bash
   git remote add tmp-graft-aep-mcp-server /tmp/aep-mcp-server-graft
   git fetch tmp-graft-aep-mcp-server
   git merge tmp-graft-aep-mcp-server/main --allow-unrelated-histories -m "graft: import aep-mcp-server with rewritten path history" --no-edit
   git remote remove tmp-graft-aep-mcp-server
   ```

---

## 4. Bazel Target Architecture

`aep-mcp-server` is excluded from Gazelle in the root `BUILD.bazel` and integrated into Bazel via [aep-mcp-server/BUILD.bazel](../aep-mcp-server/BUILD.bazel):
* `//aep-mcp-server:test`: Runs `npm run build` (`tsc`) and `npm test` (Jest unit tests) via `sh_test`.
* `//aep-mcp-server:build`: Runs `npm run build` (`tsc`) via `sh_binary`.
* `//aep-mcp-server:srcs`: Exports source and configuration filegroups.

---

## 5. CI/CD Workflows

* **[`.github/workflows/aep-mcp-server-ci.yml`](../.github/workflows/aep-mcp-server-ci.yml)**: Runs `bazel test //aep-mcp-server/...` on PRs and pushes modifying `aep-mcp-server/`.
