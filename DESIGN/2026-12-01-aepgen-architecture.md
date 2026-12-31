# `aepgen`: AEP-Native Client Library & Terraform Provider Generator

* **Date**: 2026-12-01
* **Status**: Proposed

## 1. Overview

`aepgen` is an open-source, offline-first code generator in `aep-monorepo` that takes an OpenAPI 3.x specification (with `x-aep-*` extensions and best-effort AEP pattern inference) or an `aepc` resource YAML definition and generates idiomatic, near-zero-config client libraries and Terraform providers:

- **Go** (Go 1.24+, zero external runtime dependencies)
- **TypeScript** (zero external runtime dependencies, native `fetch`)
- **Python** (dual sync + async clients over `httpx` + Pydantic v2)
- **Terraform** (static HashiCorp `terraform-plugin-framework` v6 provider composed over the generated Go SDK)

Unlike generic OpenAPI SDK generators that require heavy per-endpoint configuration for resource grouping, pagination, PATCH semantics, and Terraform entity mapping, `aepgen` leverages AEP standards (AEP-122, AEP-131–136, AEP-151, AEP-154, AEP-155, AEP-158, AEP-193, AEP-203) to produce production-grade clients with zero configuration beyond the target package/module/provider name.

---

## 2. High-Level Architecture

```text
OpenAPI 3.x (JSON/YAML)  or  aepc resource YAML
                    │
                    ▼
        aep-lib-go/pkg/api (*api.API)         ← Single canonical IR
                    │                           (+ FallbackOperations[] + Diagnostics[])
                    ▼
        aepgen/internal/model (*model.Spec)   ← Thin deterministic lowering layer
                    │                           (+ JSON IR export via `aepgen ir`)
        ┌───────────┼───────────┬─────────────┐
        ▼           ▼           ▼             ▼
    gen/go     gen/ts      gen/python   gen/terraform
   (zero-dep) (zero-dep) (httpx+Pyd v2) (TF Plugin Framework
        │                                composed over gen/go)
        └───────────┴───────────┴─────────────┘
                    │
                    ▼
     aepgen/internal/manifest (.aepgen-manifest.json)
```

### Key Architectural Decisions

1. **Single Canonical IR (`aep-lib-go/pkg/api`):**
   `aepgen` reuses `*api.API` directly across `aepc`, `aepcli`, `aep-e2e-validator`, `aepbase`, and `aepgen` rather than maintaining a duplicate OpenAPI parser or parallel IR.
2. **Never Drop Non-AEP Endpoints:**
   Paths that match AEP resource/collection/custom-method patterns receive full AEP-native code generation. Unmatched paths (e.g., `/health`, `/me`, `/v1/search`) are preserved as `FallbackOperations` on `*api.API` so every operation in the OpenAPI spec remains callable in the generated SDKs.
3. **Thin Deterministic Lowering (`aepgen/internal/model`):**
   Every generator consumes the same lowered `*model.Spec` that handles:
   - Deterministic sorting of all maps (resources, methods, properties, parameters, schemas, enums).
   - Hoisting anonymous inline object and enum schemas into collision-safe named types.
   - Computing `Read`, `CreateInput`, and `UpdateInput` views from `ReadOnly`, `WriteOnly`, `Required`, and `x-aep-field.behavior` (`OUTPUT_ONLY`, `IMMUTABLE`, `REQUIRED`, `INPUT_ONLY`).
   - Pre-parsing single-pattern and multi-pattern path templates into parent and ID parameters.
   - Normalizing `SecuritySchemes` and LRO response/metadata schemas.
   - Exporting the lowered IR as deterministic JSON via `aepgen ir`.
4. **Zero Runtime Coupling to `aepgen` or `aep-lib-go`:**
   Each generated SDK embeds a small, self-contained internal runtime (`internal/runtime/` in Go, `src/_runtime/` in TypeScript, `_runtime/` in Python).
5. **Manifest-Safe Regeneration (`.aepgen-manifest.json`):**
   `aepgen` tracks every generated file path and its SHA-256 hash. Re-running `aepgen` updates unchanged generated files, prunes stale generated files when resources are removed, preserves all user-authored files untouched, and refuses to overwrite hand-edited generated files unless `--force` is passed.

---

## 3. CLI & Configuration

Single-target usage requires no config file:

```bash
aepgen inspect  spec.yaml
aepgen ir       spec.yaml
aepgen generate --lang go        --module github.com/acme/sdk-go spec.yaml -o ./sdk-go
aepgen generate --lang ts        --package @acme/sdk             spec.yaml -o ./sdk-ts
aepgen generate --lang python    --package acme_sdk              spec.yaml -o ./sdk-py
aepgen generate --lang terraform --provider acme                 spec.yaml -o ./terraform-provider-acme
```

An optional `aepgen.yaml` config file allows multi-target generation in a single command (`aepgen generate -c aepgen.yaml`) while keeping CLI flags as overrides.

---

## 4. Target SDK Ergonomics

All language SDKs share a consistent set of production features out of the box:

- **Built-in Retries & Backoff:** Automatic exponential backoff with jitter on HTTP `429` and `5xx` (plus transient network errors), respecting `Retry-After` headers. Retries apply automatically to idempotent methods (`GET`, `PUT`, `DELETE`) and to `POST` requests carrying an AEP-155 `request_id` (auto-generated when `SupportsRequestID` is true). Configurable via client/request options (including `maxRetries: 0` to disable).
- **Raw Response Inspection:** Per-request access to HTTP status code and headers (e.g., rate-limit headers, request IDs) without dropping down to raw HTTP calls (`WithRawResponse(&resp)` in Go, `.withRawResponse()` in TS/Python).
- **Generated `README.md` + `SKILL.md`:** Every generated repository includes a ready-to-use `README.md` with quickstart and per-resource usage examples, plus an Agent `SKILL.md` documenting client initialization, resource methods, pagination, LROs, and error handling so AI coding agents can use the generated SDK accurately.

### 4.1 Go (`--lang go`)
- Go 1.24+, zero external runtime dependencies (`net/http`).
- Resource services on `Client` (e.g., `client.Books.Create/Get/List/Update/Apply/Delete` + custom methods) and `client.Operations.<OpID>` for fallback endpoints.
- **Pagination (AEP-158):** `iter.Seq2[*Book, error]` for streaming items + `.Pages()` for page-by-page iteration (exposing `NextPageToken` and `Unreachable`).
- **JSON Merge Patch (AEP-134):** Generic tri-state `Opt[T]` (`Unset[T]()`, `Set(v)`, `Null[T]()`) to distinguish omitted fields from explicit `null` clears.
- **LROs (AEP-151):** Generic `Operation[T, M]` with `.Wait(ctx)` polling and typed response/metadata decoding.
- **ETags (AEP-154):** `WithIfMatch(etag)` request option.
- **Errors (AEP-193):** RFC 9457 `*ProblemError` with helper predicates (`IsNotFound`, `IsPreconditionFailed`, `IsConflict`, etc.).
- **Retries & Raw Response:** Built-in exponential backoff with `Retry-After` + AEP-155 `request_id`; `WithRawResponse(*http.Response)` option.

### 4.2 TypeScript (`--lang ts`)
- Zero external runtime dependencies, native `fetch` (Node 20+, Deno, Bun, browsers, edge runtimes), strict ESM/CJS types.
- **Pagination:** `AsyncIterable<Book>` + `.pages()`.
- **JSON Merge Patch:** `undefined` (omit) vs `null` (clear).
- **LROs:** `Operation<T, M>` with `.wait({ signal, pollIntervalMs })` supporting `AbortSignal`.
- **Errors:** Typed `ProblemError` hierarchy (`NotFoundError`, `ConflictError`, `PreconditionFailedError`, etc.).
- **Retries & Raw Response:** Automatic retries with `Retry-After` + AEP-155 `request_id`; `.withRawResponse()` wrapper.

### 4.3 Python (`--lang python`)
- Dual `Client` (sync) and `AsyncClient` (async) over `httpx` + Pydantic v2 models, PEP 561 `py.typed`.
- `TypedDict` / kwarg inputs for ergonomic IDE autocomplete without verbose request-object boilerplate.
- **Pagination:** `SyncPageIterator[Book]` and `AsyncPageIterator[Book]` with `.pages()`.
- **JSON Merge Patch:** `OMIT` sentinel vs `None` (explicit `null`).
- **LROs:** `Operation[T, M]` / `AsyncOperation[T, M]` with `.wait()`.
- **Errors:** Typed `ProblemError` subclasses.
- **Retries & Raw Response:** Exponential backoff with `Retry-After` + AEP-155 `request_id`; `.with_raw_response` accessor.

---

## 5. Terraform Provider Generation (`--lang terraform`)

### 5.1 Design Goal: Match `terraform-provider-aep` Unless Breaking AEP

`aepgen` generates a static HashiCorp [Terraform Plugin Framework](https://developer.hashicorp.com/terraform/plugin/framework) (protocol v6) provider **composed over the generated Go SDK** (`internal/sdk/` embedded by default, or an external `--go-sdk-module` import).

The generated HCL surface matches [`aep-dev/terraform-provider-aep`](https://github.com/aep-dev/terraform-provider-aep) wherever it does not conflict with the AEP specification or Terraform Plugin Framework invariants:

| Area | `terraform-provider-aep` | `aepgen` Terraform Provider | Rationale |
| :--- | :--- | :--- | :--- |
| **Provider `headers`** | `headers = map(string)` | **Match** (`headers`, plus optional `endpoint`, `request_timeout`, and `securitySchemes` auth attrs with env fallbacks) | Existing HCL works unchanged; additive auth/endpoint config. |
| **Resource name** | `<provider>_<singular>` | **Match** (`<provider>_<singular_snake>`) | Exact parity. |
| **Parent path parameters** | Exact `{param}` name from `PatternElems[:len-1]` (`-` → `_`), `Required: true`, `RequiresReplace()`, omitted from JSON body | **Match** for single-pattern resources | Exact parity (e.g., `publisher` or `publisher_id`). |
| **Multi-pattern resources (AEP-122)** | Unsupported | Single `parent` string (`Required: true`, `RequiresReplace()`, regex validator) | Required by AEP-122. |
| **`path` attribute** | `Computed: true`, canonical resource key & `ImportState` passthrough | **Match** + `UseStateForUnknown()` | Exact parity; prevents unnecessary plan diffs. |
| **`id` attribute (AEP-133)** | `Optional: true` if user-settable, else `Computed: true` | `Optional: true, Computed: true` + `RequiresReplace()` + `UseStateForUnknown()` when user-settable; `Computed: true` + `UseStateForUnknown()` otherwise | Prevents TF Framework error when user omits optional `id` and server generates one. |
| **Attribute naming** | `ToSnakeCase(jsonName)` with `@` stripped | **Match** | Exact parity. |
| **Collection data source** | `results` list attribute + parent params | `data "<provider>_<plural>"` with **`results`** list attribute + parent params + optional `filter`/`order_by`/`skip` + `unreachable` (when supported) | Preserves `results` attribute name; uses `<plural>` so singular `Get` can use `<singular>`. |
| **Singular data source** | Not implemented | `data "<provider>_<singular>"` (lookup by `path` or parent params + `id`) | Additive AEP-131 `Get` support. |
| **OpenAPI `number` / `integer`** | `NumberAttribute` / `Int64Attribute` | **Match** | Exact parity; avoids float precision drift. |
| **`GoogleProtobufValue` / free-form `object`** | `StringAttribute` | `StringAttribute` (`jsontypes.NormalizedType`) | HCL-compatible JSON string with semantic equality. |
| **`etag` (AEP-154)** | Dropped | `Computed: true` (no `UseStateForUnknown()`) + automatic `If-Match` when `SupportsIfMatch` | Required for AEP-154 optimistic concurrency. |
| **Field behaviors (AEP-203)** | `ReadOnly` & `Required` only | `OUTPUT_ONLY`/`ReadOnly` → `Computed` (without `UseStateForUnknown()`); `IMMUTABLE` → `RequiresReplace()`; `WriteOnly`/`INPUT_ONLY` → `Sensitive` + preserved across `Read` | Required by AEP field behavior spec. |
| **Update (AEP-134)** | Full body PATCH | Plan-vs-State diff via Go SDK `Opt[T]` (`Unset` / `Set` / `Null`); skips PATCH on no-op; falls back to full-body `Apply` if `Update == nil` | Required by AEP-134 (RFC 7396 Merge Patch). |
| **LROs (AEP-151)** | Unsupported | Automatic `op.Wait(ctx)` + `timeouts` block (`create`, `update`, `delete`) on LRO resources | Required by AEP-151. |
| **404 Drift on `Read`** | Returned error | `resp.State.RemoveResource(ctx)` on HTTP 404 | Standard Terraform drift handling. |
| **Delete `force` (AEP-135)** | Unsupported | Optional `force_destroy` (`Bool`, default `false`) when `Delete.SupportsForce` | Exposes AEP-135 force delete. |

### 5.2 Resource Eligibility & Lifecycle Details
- **Skipped from Terraform:** The special `"operation"` resource (AEP-151) and non-AEP fallback endpoints (remain available in the Go SDK).
- **Read-only resources (`Get` only):** Emitted as singular data sources (and collection data sources if `List` exists), not managed resources.
- **No-`Delete` resources (e.g., `isbn` in `bookstore.yaml`):** Emitted as managed resources whose `Delete` adds a warning diagnostic and removes the resource from state.
- **No-`Update`/No-`Apply` resources:** All writable attributes automatically receive `RequiresReplace()`.
- **`ImportState`:** `resource.ImportStatePassthroughID(ctx, path.Root("path"), req, resp)`. The subsequent `Read()` parses `resp.Path` against the resource pattern to hydrate parent parameters and `id`.
- **Validators:** OpenAPI `enum`, `minLength`, `maxLength`, `pattern`, `minimum`, `maximum`, `minItems`, `maxItems` map to `terraform-plugin-framework-validators`.
- **Packaging & Docs:** Generates Terraform Registry-ready `docs/`, `examples/` (including `import.sh`), `terraform-registry-manifest.json`, `.goreleaser.yml`, `GNUmakefile`, `README.md`, and `SKILL.md`.

---

## 6. Verification & Testing Strategy

Every generator is verified inside `bazel test //...`:
1. **Unit & Golden Tests:** Schema edge cases, lowering determinism, manifest regeneration safety, and generated code formatting.
2. **Compile & Static Checks:** Generated Go SDK and Terraform provider compile cleanly (`go build ./...`, `go vet ./...`); generated TypeScript typechecks cleanly; generated Python passes syntax/type verification.
3. **Live In-Process E2E Tests:** Generated Go SDK, TypeScript/Python SDKs (where runtime is available), and Terraform provider run live CRUD, Merge Patch, pagination, custom methods, LRO, ETag, ImportState, and 404 drift tests against in-repo servers (`aepc/example/service` and/or `aepbase/pkg/aepbasetest`).

---

## 7. Stacked PR Implementation Roadmap

Already merged on `main`:
- **PR #16:** `feat(aep-lib-go): expand OpenAPI 3.x schema, security, and LRO metadata parsing`
- **PR #17:** `feat(aep-lib-go): complete AEP method, pagination, ETag, and multi-pattern parsing`

Remaining PR stack:
1. **Design PR:** `docs(design): add AEP client and Terraform generator architecture doc` (`DESIGN/2026-12-01-aepgen-architecture.md`)
2. **PR 4:** `feat(aep-lib-go): preserve non-resource fallback operations and parsing diagnostics`
3. **PR 5:** `feat(aepgen): scaffold module, CLI, manifest engine, and inspect command` (also adds `./aepgen` to `go.work` and `"aepgen"` to `DEPENDENT_MODULES` in `scripts/sync-deps.py`)
4. **PR 6:** `feat(aepgen): add deterministic codegen model lowering and JSON IR export`
5. **PR 7:** `feat(aepgen): implement zero-dep Go client library generator` (includes built-in retries/backoff with `Retry-After` + AEP-155 `request_id`, `WithRawResponse`, and generated `README.md` + `SKILL.md`)
6. **PR 8:** `test(aepgen): add live bookstore E2E test suite for generated Go SDK`
7. **PR 9:** `feat(aepgen): implement zero-dep TypeScript client library generator` (includes retries/backoff, `.withRawResponse()`, and generated `README.md` + `SKILL.md`)
8. **PR 10:** `feat(aepgen): implement sync and async Python client library generator` (includes retries/backoff, `.with_raw_response`, and generated `README.md` + `SKILL.md`)
9. **PR 11:** `feat(aepgen): implement Terraform Plugin Framework provider generator` (aligned with `terraform-provider-aep` conventions unless breaking AEP spec, composed over generated Go SDK, with Registry `docs/` + `examples/`, `README.md` + `SKILL.md`, and live E2E tests)
10. **PR 12:** `chore(aepgen): add release workflow, migrate legacy aepc terraform example, and update docs`
