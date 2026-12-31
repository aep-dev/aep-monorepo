# OpenAPI Documentation Overlay Generator (`aepgen docs overlay`)

* **Date**: 2026-12-27
* **Status**: Proposed

## 1. Overview

Rather than building a custom AEP documentation renderer or hosting platform, AEP enriches standard OpenAPI specifications so teams can build great documentation on top of the platforms they already use (**Scalar, Mintlify, Redocly, ReadMe, Fern, Bump.sh**).

`aepgen docs overlay` reads a clean AEP OpenAPI 3.x specification (or `aepc` resource YAML) through the existing `aep-lib-go` (`*api.API`) → `aepgen` (`*model.Spec`) pipeline and produces:

1. **A standard OpenAPI Overlay v1.0.0 (`openapi.overlay.yaml`)** containing deterministic JSONPath enrichment actions, keeping the author's source OpenAPI specification untouched.
2. **An optional pre-merged docs-ready specification (`openapi.docs.yaml`)** produced by applying the overlay in-process for platforms that consume a single OpenAPI URL/file.

```text
Clean AEP OpenAPI 3.x (with human-authored resource examples)
                       │
          ┌────────────┴────────────┐
          ▼                         ▼
   Raw OpenAPI AST         *api.API ──► *model.Spec
          │                         │
          └────────────┬────────────┘
                       ▼
           aepgen docs overlay (Passes 1–5)
                       │
          ┌────────────┴────────────┐
          ▼                         ▼
  openapi.overlay.yaml      openapi.docs.yaml
  (OpenAPI Overlay 1.0.0)   (Pre-merged Combined Spec)
          │                         │
          └────────────┬────────────┘
                       ▼
  Scalar | Mintlify | Redocly | ReadMe | Fern | Bump.sh
```

---

## 2. Root Data Philosophy: Human-Authored Resource Examples

Auto-generating synthetic placeholder data (`"string"`, `0`) without domain context produces low-value documentation. Instead, AEP leverages its resource-oriented model: **a human writes one realistic example per resource directly in standard OpenAPI**, and `aepgen` deterministically translates that example into every standard/custom method and every client surface.

### Where Examples Live (Standard OpenAPI, Zero Custom Format)

Authors attach examples directly to resource schemas using standard OpenAPI 3.1 `examples` (array) or OpenAPI 3.0 `example` (object):

```yaml
components:
  schemas:
    book:
      type: object
      x-aep-resource:
        type: bookstore.example.com/book
        singular: book
        plural: books
        parents: [publisher]
        patterns:
          - publishers/{publisher_id}/books/{book_id}
      properties:
        path: { type: string, readOnly: true }
        edition: { type: integer, format: int32 }
        isbn: { type: array, items: { type: string } }
        price: { type: integer, format: int32 }
        published: { type: boolean }
      examples:
        - path: publishers/penguin-classics/books/dune
          edition: 1
          isbn: ["978-0441172719"]
          price: 18
          published: true
```

For explicit `PATCH` deltas or custom method (`:action`) request payloads, authors may optionally provide standard operation-level `requestBody.content[*].example` or `.examples` (including `$ref` to `#/components/examples/...`).

### Single-Resource Projection

From a single human-authored resource example, `aepgen` builds one language-agnostic `SampleCall` per operation so every code tab uses identical domain IDs and values:

| Operation | Mechanical Projection from Human Resource Example |
| :--- | :--- |
| **Path parameters** | Parsed from the example's `path` against the resource's AEP-122 pattern (`publisher_id="penguin-classics"`, `book_id="dune"`). |
| **`Get`** | Path args from `path`; response = example resource with `writeOnly`/`INPUT_ONLY` fields stripped. |
| **`List`** | Parent path args; response wraps all schema examples in `{ "<items_field>": [...], "<next_page_token_field>": "" }`. |
| **`Create` (`POST`)** | Parent path args; body projected to `CreateFields` (strips `readOnly`/`OUTPUT_ONLY`, `path`, `etag`). Passes `?id=` when `SupportsUserSettableID` is true. |
| **`Apply` (`PUT`)** | Full path args; body projected to `CreateFields`. |
| **`Update` (`PATCH`)** | Full path args; uses explicit operation-level `PATCH` example if present, or diffs two schema examples sharing the same `path`, or selects up to 2 mutable `UpdateFields` from the human's example resource. |
| **`Delete`** | Full path args parsed from `path`. |
| **Custom Methods (`:action`)** | Resource `path` (or parent path for collection custom methods) + operation-level or request-schema example if the method accepts a body. |

**Missing or invalid examples:** When a resource has no human-authored example (or its `path` fails to match any declared AEP-122 pattern), `aepgen` emits a clear diagnostic warning and skips example/snippet generation for that resource rather than fabricating dummy values. Passing `--strict` turns missing/invalid example diagnostics into a non-zero exit for CI enforcement.

---

## 3. What We Add in the Overlay (5 Enrichment Passes)

All overlay actions are **deterministic** (sorted keys/tags/samples) and **non-destructive** (existing author-written `summary`, `example`/`examples`, `description` prose, tag metadata, property annotations, and distinct `x-codeSamples` labels are preserved). Whenever an existing array property (`tags`, `x-tagGroups`, `x-badges`) is rewritten, a preceding `remove: true` action is emitted before `update` so external OpenAPI Overlay 1.0.0 engines that concatenate array updates do not duplicate items.

### Pass 1: Operation Titles & Resource Hierarchy Navigation
- **Operation `summary`:** Synthesizes readable titles (`Get Book`, `List Books`, `Create Book`, `Update Book`, `Apply Book`, `Delete Book`, `Archive Book`) when missing.
- **Operation `tags`:** Assigns each operation to its canonical resource tag (`book`, `publisher`, `book-edition`) and isolates AEP-151 `operation` endpoints under `operation`.
- **Nested root `tags[]`:**
  - **OAS 3.2 mode (default, `--oas-version 3.2`):** Emits `summary`, `parent` (derived from `Resource.Parents` for single-parent non-operation resources so `Publishers → Books → Book Editions` nests automatically), `kind: nav`, `description` (resource prose + canonical path patterns), and `x-displayName` fallback, while preserving all existing author tag fields (`externalDocs`, custom `x-*`, etc.).
  - **OAS 3.1 mode (`--oas-version 3.1`):** Omits OAS 3.2-only tag fields (`parent`, `summary`, `kind`) and emits `x-displayName` and `x-tagGroups` (including author-defined non-AEP tags in a trailing `Other` group).

### Pass 2: Semantic Badges & Field Behavior Signals
- **Operation badges** (`x-badges` + OAS 3.2 `kind: badge` tags in 3.2 mode):
  - `Long-Running` (AEP-151 LRO)
  - `Custom Method` (AEP-136 `:action`)
  - `Idempotent` (AEP-155 `request_id` on `Create`, or `Apply`)
  - `ETag` (AEP-154 `If-Match`)
- **Schema property enrichments:**
  - Sets `readOnly: true` for `OUTPUT_ONLY` and `writeOnly: true` + `x-sensitive-data: true` for `INPUT_ONLY` only when those keys are not already explicitly declared by the author.
  - Annotates non-`readOnly` `IMMUTABLE` fields with an `Immutable` badge (`x-badges`) and description note (OpenAPI has no native `immutable` keyword).
  - Appends cross-reference notes for `x-aep-field.resource_reference` fields showing the referenced resource type and local pattern (service-scoped so cross-service references are never falsely matched to local resources).
  - Adds deterministic `x-order` when not already specified by the author (`path` → `id` → required writable → optional writable → other `readOnly` → `etag`).

### Pass 3: Non-Destructive Markdown Behavioral Callouts
Appends concise, idempotent Markdown callouts to operation descriptions based on the capabilities detected in `*model.Spec`:
- **LRO (AEP-151):** Notes async `Operation` return, polling path (`GET /operations/{operation_id}`), and resolved `response` / `metadata` schema names from `x-aep-long-running-operation`.
- **`PATCH` (AEP-134):** Documents RFC 7396 JSON Merge Patch semantics (*omitted fields unchanged; explicit `null` clears nullable fields*), lists `IMMUTABLE` fields, and notes `If-Match` concurrency if supported.
- **`List` (AEP-132 / AEP-158 / AEP-160):** Summarizes pagination (`max_page_size`, `page_token`, `next_page_token`) and supported query options (`filter`, `order_by`, `skip`, `unreachable`).
- **`Create` / `Delete`:** Notes user-settable `?id=` (AEP-133), `?request_id=` idempotency (AEP-155), and `?force=true` cascading delete (AEP-135).

### Pass 4: Projected Request & Response Examples
When a human-authored resource example exists and the operation does not already declare `example` or `examples`, emits behavior-aware `example` payloads on `requestBody` (`Create`/`Apply`/`Update`) and `2xx` `responses` (`Get`/`List`/`Create`/`Update`/`Apply`).

### Pass 5: Synchronized Multi-Surface `x-codeSamples`
Renders the shared `SampleCall` into `x-codeSamples` tabs on each operation:
- **cURL (`shell`)** — enabled by default; uses `ServerURL`, `AuthSchemes` header, `application/merge-patch+json` on `PATCH`, and exact projected JSON.
- **Go SDK (`go`)** — enabled via `--go-module` / `--go-package`; matches `aepgen --lang go` signatures (`Create<Singular>Input`, `Update<Singular>Input` with `Set(...)`, `WithCreateID(...)`, `for item, err := range client.<Plural>.List(...)`, `op.Wait(ctx)`).
- **CLI (`shell`, label `aepcli`)** — enabled via `--cli`; matches `aepcli` command and flag syntax (`<cli> <singular> create [id] --<parent> ...`, `get`, `list`, `update`, `delete`, `:<custom>`).
- **Terraform (`hcl`)** — enabled via `--terraform`; emits `resource "<provider>_<singular_snake>"` (Create/Update/Apply) and `data "<provider>_<singular_snake>"` / `data "<provider>_<plural_snake>"` (Get/List).

*(TypeScript and Python `x-codeSamples` renderers will plug into the same `SampleCall` pipeline as those `aepgen` targets land.)*

---

## 4. How Downstream Platforms Consume & Present the Overlay

### Ingestion Modes

1. **Native Overlay ingestion (Mintlify, Redocly):**
   Commit both `openapi.yaml` and `openapi.overlay.yaml` and point the platform config at both. The platform applies the overlay's JSONPath `actions` at build time without modifying the source spec.
2. **Pre-merged Combined Spec ingestion (Scalar, ReadMe, Bump.sh, Fern, Swagger UI — also works with Mintlify & Redocly):**
   Run `aepgen docs overlay spec.yaml --merged openapi.docs.yaml` in CI and publish/reference the merged spec directly.

### Downstream Presentation Matrix

| Overlay Feature | Scalar | Mintlify | Redocly | ReadMe / Fern / Bump.sh |
| :--- | :--- | :--- | :--- | :--- |
| **`tags[].parent` + `summary` (OAS 3.2)** | Expandable multi-level sidebar tree (`Publishers → Books → Book Editions`) | Nested sidebar groups | Nested sidebar groups | Flat tags using `tags` + `x-displayName` |
| **`x-tagGroups` + `x-displayName` (OAS 3.1)** | Sidebar tree fallback when OAS 3.2 `parent` is absent | Reads `x-displayName` (ignores `x-tagGroups`) | Sidebar group sections | Supported by Bump.sh; others use `tags` |
| **`summary` + Markdown callouts** | Clean endpoint sidebar titles + formatted callout blocks | Clean page titles + formatted Markdown callouts | Clean sidebar titles + Markdown callouts | Clean titles + Markdown callouts |
| **`x-badges` / OAS 3.2 `kind: badge`** | Colored pills on operations, sidebar items, **and** schema properties | Colored pills on operations via OAS 3.2 `kind: badge` | Colored pills on operation headers | Safely ignored (Markdown callouts still render) |
| **`readOnly` / `writeOnly` + `x-sensitive-data` + `x-order`** | Hides `readOnly` in Try-It requests; masks sensitive fields; ordered properties | Hides `readOnly` in playground; accurate field labels | Marks read/write-only clearly | Accurate request/response tables & playgrounds |
| **`example` payloads** | Pre-populates request/response preview & Try-It client | Pre-populates playground & response panel | Renders example request/response tabs | Renders example payloads |
| **`x-codeSamples`** | Right-hand code tabs (cURL, Go SDK, `aepcli`, Terraform) | Right-hand language switcher tabs | Right-hand code sample tabs | Right-hand code sample tabs |

---

## 5. CLI Usage

```bash
# PR 1: Structural overlay (navigation, summaries, badges, behavioral callouts, field annotations)
aepgen docs overlay spec.yaml -o ./docs/openapi.overlay.yaml

# Also emit a pre-merged docs-ready spec for single-file platforms (Scalar, ReadMe, etc.)
aepgen docs overlay spec.yaml \
  -o ./docs/openapi.overlay.yaml \
  --merged ./docs/openapi.docs.yaml

# Strictly OAS 3.1-compatible output (uses x-tagGroups/x-displayName instead of OAS 3.2 Tag fields)
aepgen docs overlay spec.yaml --oas-version 3.1 -o ./docs/openapi.overlay.yaml

# PR 2 (planned): Add synchronized multi-surface x-codeSamples from human-authored resource examples
aepgen docs overlay spec.yaml \
  --go-module github.com/acme/bookstore-go \
  --cli "aepcli bookstore" \
  --terraform bookstore \
  --strict \
  -o ./docs/openapi.overlay.yaml \
  --merged ./docs/openapi.docs.yaml
```

---

## 6. Phased Implementation Plan

1. **PR 1 (merged in #30) — Structural Overlay Engine & CLI:**
   - Design document (`DESIGN/2026-12-27-openapi-docs-overlay.md`).
   - Preserve raw OpenAPI JSON in `aepgen/internal/loader` so overlays inspect and merge cleanly without losing unmodeled OpenAPI fields.
   - Implement `aepgen/internal/docs/overlay` covering Passes 1–3 (operation summaries, nested OAS 3.2 / 3.1 resource navigation, semantic badges, schema property behavior/reference/order annotations including `allOf`, and non-destructive Markdown behavioral callouts) plus an in-process OpenAPI Overlay v1.0.0 applier (`--merged`).
   - Add `aepgen docs overlay` CLI command and full unit/integration tests.
2. **PR 2a — Example IR, Pluggable `SnippetRenderer`s, and Overlay Passes 4 & 5:**
   - See [DESIGN/2026-12-27-examples-ir.md](2026-12-27-examples-ir.md).
   - Extract human-authored examples from standard OpenAPI `components.schemas.<resource>.examples` / `.example` and operation-level `requestBody` examples into a typed, deterministic `*examples.Catalog` IR.
   - Implement `SnippetRenderer` on `gen/golang` and `gen/terraform` plus built-in `curl` and `aepcli` renderers, wire Passes 4 & 5 into `docs/overlay` + CLI (`--go-module`, `--cli`, `--terraform`, `--strict`, `aepgen docs examples`), and compile-check generated Go snippets against the generated Go SDK.
3. **PR 2b — Wire Example IR Into Client Library Docs:**
   - Pass `*examples.Catalog` via `gen.Options.Examples` into `gen/golang` (`README.md`, `SKILL.md`) and `gen/terraform` (`docs/`, `examples/*.tf`, `import.sh`, `README.md`, `SKILL.md`).

