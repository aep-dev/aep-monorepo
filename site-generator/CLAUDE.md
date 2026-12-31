# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with `site-generator`.

## Development Commands

| Command                  | Description                                 |
| ------------------------ | ------------------------------------------- |
| `npm install`            | Install dependencies                        |
| `npm run dev`            | Start local development server at port 4321 |
| `npm run build`          | Build production site to `./dist/`          |
| `npm run preview`        | Preview build locally                       |
| `npm test`               | Run test suite using Jest                   |
| `npm run prettier:check` | Check code formatting with Prettier         |
| `npm run prettier:write` | Format all code with Prettier               |

## Local Development Setup

Configure external repository paths via environment variables (`api-linter` is
automatically detected from `../api-linter` in the monorepo when
`AEP_LINTER_LOC` is unset):

```bash
export AEP_LOCATION="../aeps"                    # Main AEP documentation repo
export AEP_COMPONENTS_LOC="../aep-components"    # JSON schema components repo
export AEP_OPENAPI_LINTER_LOC="../aep-openapi-linter" # (Optional) OpenAPI linter repo
export AEP_EDITION_2026="../aeps-2026"           # (Optional) 2026 edition branch
npm run dev
```

Use `./scripts/serve.sh` as a convenience wrapper for sibling directories, or
`./scripts/build.sh` to clone missing external repos into `/tmp` and run a full
production build.

## Architecture Overview

This is a single-stage Astro 5 / Starlight site powered by a custom Content
Layer loader (no pre-build code generation into `src/` or `public/`):

- **`src/content/sources.ts`**: Resolves content repo paths from environment
  variables + `aep-editions.json`, and computes AEP slug redirects for
  `astro.config.mjs`.
- **`src/content/aep-markdown.ts`**: Validates Jinja2 tags, expands `{% sample %}`
  directives into fenced code blocks, converts callouts into Starlight `:::`
  asides, expands `{% tab proto %}` / `{% tab oas %}` into synced
  `<starlight-tabs>`, formats linter rules, and builds `llms.txt`.
- **`src/content/loader.ts`**: Custom Astro Content Layer loader (`aepDocsLoader`)
  used in `src/content.config.ts`. Combines local docs (`src/content/docs/index.mdx`)
  with AEPs across editions, overview pages, blog posts, and linter rules.
- **`src/plugins/remark-aep.ts`**: AST-safe Remark plugin for edition-aware AEP
  links, RFC-2119 keyword styling, and code fence normalization.
- **`src/plugins/astro-aep-tabs.js`**: Registers the synced `<starlight-tabs>`
  custom elements for Markdown-rendered tabs.
- **`src/utils/site-structure.ts` & `src/utils/aep-content.ts`**: Derive sidebar
  navigation, `aep_list` pages, and edition diffs directly from
  `getCollection("docs")`.
- **Static endpoints (`src/pages/`)**: `llms.txt.ts`,
  `json-schema/[...path].ts`, and `blog/[asset].ts` emit non-HTML outputs
  directly into `dist/`.

## Code Formatting

Run `npm run prettier:write` after making changes so `npm run prettier:check`
passes in CI.
