# Example IR & Pluggable Snippet Renderers (`aepgen/internal/examples`)

* **Date**: 2026-12-27
* **Status**: Proposed

## 1. Overview

AEP APIs are resource-oriented: a single human-authored example resource in standard OpenAPI (`components.schemas.<resource>.examples` or `.example`) carries enough domain context to project cleanly into every standard/custom method (`Get`, `List`, `Create`, `Update`, `Apply`, `Delete`, `:action`) and every client surface (`cURL`, Go SDK, Terraform HCL, `aepcli`, and future TypeScript/Python SDKs).

To avoid duplicating OpenAPI example extraction, AEP-122 path parsing, AEP-203 field filtering, or RFC 7396 Merge Patch diffing across generators, `aepgen/internal/examples` introduces a **canonical, typed, deterministic Example IR (`*examples.Catalog`)** alongside a narrow **`SnippetRenderer` interface**.

The same Example IR powers **both**:
1. **OpenAPI Documentation Overlays (`aepgen docs overlay` — PR 2a):** Operation `example` payloads (Pass 4) and synchronized multi-surface `x-codeSamples` tabs (Pass 5) for Scalar, Mintlify, Redocly, ReadMe, Fern, and Bump.sh.
2. **Generated Client Library Documentation (PR 2b):** Real domain examples inside generated Go/TS/Python `README.md` & `SKILL.md` files and Terraform provider `docs/`, `examples/*.tf`, and `import.sh` files.

```text
OpenAPI 3.x (components.schemas.<r>.examples / .example + optional operation examples)
                       │
                       ▼
           aep-lib-go/pkg/openapi (*openapi.OpenAPI, Example/Examples)
                       │
          ┌────────────┴────────────┐
          ▼                         ▼
   *openapi.OpenAPI        *api.API ──► *model.Spec
          │                         │
          └────────────┬────────────┘
                       ▼
     aepgen/internal/examples.Build(spec, doc, opts)
                       │
                       ▼
        *examples.Catalog  (Typed Value AST + OperationExample[] + diagnostics.Diagnostic[])
                       │
       ┌───────────────┼───────────────┬───────────────┬──────────┐
       ▼               ▼               ▼               ▼          ▼
  gen/golang     gen/terraform   (future ts/py)     aepcli       curl
SnippetRenderer SnippetRenderer  SnippetRenderer   Renderer    Renderer
       │               │               │               │          │
       └───────────────┴───────────────┴───────────────┴──────────┘
                                       │
                                       ▼
                           []examples.Snippet
                                       │
                  ┌────────────────────┴────────────────────┐
                  ▼                                         ▼
    OpenAPI Overlay (PR 2a)                     Client Library Docs (PR 2b)
    • requestBody / response `example`          • Go SDK README.md / SKILL.md
    • operation `x-codeSamples` tabs            • Terraform docs/ & examples/*.tf
```

---

## 2. Package Dependency Graph & Shared `aep-lib-go` Primitives

Shared OpenAPI example/traversal primitives (`aep-lib-go/pkg/openapi`), structured diagnostics (`aep-lib-go/pkg/diagnostics`), and CLI gating/flag rules (`aep-lib-go/pkg/cli`) live in `aep-lib-go` so `aepgen`, `aepcli`, and other tools reuse a single source of truth instead of duplicating logic per generator or tool.

`aepgen/internal/examples` sits directly above `aep-lib-go` and `aepgen/internal/model` (zero dependency on `gen` or `overlay`), avoiding circular imports so both target generators and the overlay engine can share it cleanly:

```text
aep-lib-go (openapi, diagnostics, cli) ──► model ──► examples ──► gen (gen.Options.Examples) ──► gen/golang, gen/terraform ──► docs/overlay
```

---

## 3. Core IR Types

### 3.1 Typed Value AST (`*examples.Value`)

Every JSON value from a human-authored example is bound once against its `*model.TypeRef` and `*model.NamedType` into a deterministic typed tree:

- `ValueNull` — explicit JSON `null` (critical for AEP-134 `PATCH` clears: `pkg.Null[T]()` in Go, `null` in TS, `None` in Python).
- `ValueString`, `ValueInt` (`int64`, decoded via `UseNumber()` to preserve precision), `ValueFloat`, `ValueBool`.
- `ValueEnum` — pre-resolved to `EnumName` (e.g. `BookStatusActive`) plus `EnumRaw` wire literal.
- `ValueArray` — ordered `Elements []*Value`.
- `ValueMap` — key-sorted `Entries []MapEntry`.
- `ValueObject` — `Field.JSONName`-sorted `Fields []FieldValue`, each pairing `*model.Field` with `*Value`.
- `ValueRawJSON` — canonical `json.RawMessage` for free-form `TypeAny` / `GoogleProtobufValue` fields (rendered as `json.RawMessage(...)` in Go and `jsonencode(...)` in Terraform).

### 3.2 Operation Example (`*examples.OperationExample`)

One canonical, language-agnostic invocation per OpenAPI operation:

- **OpenAPI Coordinates:** `PathKey`, `HTTPMethod`, `MethodKind` (`get`, `list`, `create`, `update`, `apply`, `delete`, `custom`).
- **AEP Context:** `Resource`, `CustomMethod`, `Pattern`.
- **Parsed Addressing:** `ResourcePath`, `ParentPath`, `ParentArgs []PathArg`, `ResourceID` — parsed directly from the human resource example's `path` against `Resource.Patterns`.
- **Method-Projected Inputs/Outputs:**
  - `QueryArgs []QueryArg` (e.g. `id` on `Create` when `SupportsUserSettableID`).
  - `Headers []HeaderArg` (e.g. `If-Match` when the example includes `etag` and `SupportsIfMatch`).
  - `ContentType` (`application/json` or `application/merge-patch+json`).
  - `RequestBody *Value` (projected to `CreateFields` for Create/Apply, minimal Merge Patch delta for Update, or custom request payload).
  - `FullResource *Value` (full desired writable resource with any Update delta merged in, so declarative targets like Terraform render complete `resource` HCL blocks on `PATCH` operations).
  - `ResponseBody *Value` (projected to `ReadFields`, or List envelope wrapping all valid schema examples).

### 3.3 Catalog Lookups & Diagnostics

`*examples.Catalog` exposes two views over the same `*OperationExample` list:
- `ForOperation(pathKey, httpMethod string) *OperationExample` (used by `docs/overlay`).
- `ForResource(singular string) *ResourceExamples` (gives `.Create`, `.Get`, `.List`, `.Update`, `.Apply`, `.Delete`, `.Custom[name]`, `.PrimaryResourcePath` — used by SDK/Terraform doc renderers).
- `FirstExample(kinds ...MethodKind) *OperationExample` (used for README Quickstarts).
- `Diagnostics []diagnostics.Diagnostic` — shared `aep-lib-go/pkg/diagnostics` warnings/errors for missing resource examples, invalid `path` patterns, or field type mismatches. Never fabricates dummy `"string"` / `0` placeholders; `--strict` fails CI when diagnostics are present.

---

## 4. `SnippetRenderer` Interface

Individual generators implement a narrow, optional interface:

```go
type SnippetMode string

const (
    SnippetModeCall       SnippetMode = "call"       // Concise operation call (x-codeSamples, SKILL.md)
    SnippetModeStandalone SnippetMode = "standalone" // Full runnable snippet with client init (README quickstart)
)

type SnippetRenderer interface {
    Name() string
    RenderSnippet(spec *model.Spec, ex *OperationExample, opts SnippetOptions) (*Snippet, error)
}
```

Returning `(nil, nil)` signals that a target intentionally does not model an operation (for example, Terraform on imperative `Delete`, custom `:action`, or `operation` resources).

---

## 5. Extraction & Projection Rules

1. **Sources:**
   - Resource schema `examples` (OAS 3.1 array) or `example` (OAS 3.0 object), supporting `components.schemas`, Swagger 2.0 `definitions`, and `allOf`.
   - Optional operation-level `requestBody.content[*].example` / `.examples` (resolving `#/components/examples/...` `$ref`s) for explicit `PATCH` deltas or custom `:action` request bodies.
   - Optional custom request schema `examples` / `example`.
2. **`PATCH` (`Update`) Resolution Precedence:**
   1. Explicit operation-level `PATCH` `requestBody` example if provided.
   2. Exact RFC 7396 diff between two schema examples sharing the same `path` (preserving explicit `ValueNull` clears).
   3. Up to 2 mutable fields from `Resource.UpdateFields` present in the first resource example.
3. **Non-Destructive Overlay Application (Passes 4 & 5):**
   - Pass 4 emits `example` only when neither `example` nor `examples` already exists on the operation's request/response media type.
   - Pass 5 merges rendered `x-codeSamples` while preserving existing author entries with distinct `label`s and emitting a preceding `remove: true` action on `$['paths'][...]['x-codeSamples']` whenever an existing array is rewritten (OpenAPI Overlay 1.0.0 compatibility).

---

## 6. Phased Delivery

- **PR 2a (this PR):** `aepgen/internal/examples` IR + validator + `curl`/`aepcli` renderers, `gen/golang` & `gen/terraform` `SnippetRenderer` implementations (with Go SDK compile-check E2E test), `docs/overlay` Passes 4 & 5, and CLI flags (`--go-module`, `--cli`, `--terraform`, `--strict`, plus `aepgen docs examples`).
- **PR 2b (follow-up):** Wire `gen.Options.Examples` in `aepgen generate` to upgrade Go SDK `README.md`/`SKILL.md` and Terraform provider `docs/`, `examples/*.tf`, and `import.sh` with human-authored examples.
