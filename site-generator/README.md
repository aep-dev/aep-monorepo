# AEP Site Generator

## Overview

The AEP Site Generator builds [aep.dev](https://aep.dev) directly from the AEP
specification, linter, and component repositories using
[Astro](https://astro.build) and [Starlight](https://starlight.astro.build).

Content is loaded in memory through an Astro 5 Content Layer loader
(`src/content/loader.ts`) and transformed via a Remark plugin
(`src/plugins/remark-aep.ts`), with no pre-build file-generation step into
`src/` or `public/`.

## Architecture

- **Content Layer loader (`src/content/loader.ts`)**: Reads AEP editions
  (configured in `aep-editions.json`), overview pages, blog posts, Protobuf
  linter rules (`api-linter`), and OpenAPI linter rules directly from their
  source directories into Starlight's `docs` collection.
- **Remark & Astro plugins (`src/plugins/`)**:
  - `remark-aep.ts`: AST-safe rewriting of edition-aware AEP links, RFC-2119
    keywords, and code fence languages (`graphviz` → `dot`, `ebnf` → plain).
  - `astro-aep-tabs.js`: Registers synced `<starlight-tabs>` custom elements for
    Protocol Buffers / OpenAPI examples.
  - `astro-mermaid.js`: Renders Mermaid diagrams client-side.
- **Static endpoints (`src/pages/`)**:
  - `llms.txt.ts`: Emits `/llms.txt` from raw AEP markdown in the collection.
  - `json-schema/[...path].ts`: Converts `aep-components` YAML schemas into JSON
    files under `/json-schema/`.
  - `blog/[asset].ts`: Serves non-markdown blog assets under `/blog/`.

## Commands

All commands are run from `site-generator/`:

| Command                  | Action                                     |
| :----------------------- | :----------------------------------------- |
| `npm install`            | Install dependencies                       |
| `npm run dev`            | Start local dev server at `localhost:4321` |
| `npm run build`          | Build production static site to `./dist/`  |
| `npm run preview`        | Preview production build locally           |
| `npm test`               | Run Jest unit tests                        |
| `npm run prettier:check` | Verify Prettier formatting                 |
| `npm run prettier:write` | Format files with Prettier                 |
