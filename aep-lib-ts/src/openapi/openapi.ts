import {
  OpenAPI,
  OAS2,
  OAS3,
  ContentType,
  Parameter,
  Schema,
  Response,
  RequestBody,
} from "./types.js";

import yaml from "js-yaml";

/**
 * Resolves a local RFC 6901 JSON Pointer (e.g. `#/$defs/SubType` or
 * `#/components/schemas/Book`) against the provided document.
 */
export function resolveJsonPointer(doc: unknown, ref: string): unknown {
  if (!ref.startsWith("#")) {
    return undefined;
  }
  if (ref === "#" || ref === "#/") {
    return doc;
  }
  const segments = ref
    .slice(2)
    .split("/")
    .map((s) => s.replace(/~1/g, "/").replace(/~0/g, "~"));
  let current: unknown = doc;
  for (const seg of segments) {
    if (
      current === null ||
      typeof current !== "object" ||
      !(seg in (current as Record<string, unknown>))
    ) {
      return undefined;
    }
    current = (current as Record<string, unknown>)[seg];
  }
  return current;
}

/**
 * Normalizes OpenAPI 3.1 type arrays (e.g. `["string", "null"]`) into a single
 * scalar `type` string with `nullable: true`, matching `aep-lib-go`'s
 * `Schema.UnmarshalJSON` behavior. Recursively normalizes nested schemas.
 */
export function normalizeSchema(schema: Schema): Schema {
  const normalized: Schema = { ...schema };

  if (Array.isArray(normalized.type)) {
    let scalarType: string | undefined;
    for (const t of normalized.type) {
      if (t === "null") {
        normalized.nullable = true;
      } else if (scalarType === undefined) {
        scalarType = t;
      }
    }
    normalized.type = scalarType;
  }

  if (normalized.items) {
    normalized.items = normalizeSchema(normalized.items);
  }
  if (normalized.properties) {
    const props: Record<string, Schema> = {};
    for (const [key, prop] of Object.entries(normalized.properties)) {
      props[key] = normalizeSchema(prop);
    }
    normalized.properties = props;
  }
  if (
    normalized.additionalProperties &&
    typeof normalized.additionalProperties === "object"
  ) {
    normalized.additionalProperties = normalizeSchema(
      normalized.additionalProperties,
    );
  }
  if (normalized.oneOf) {
    normalized.oneOf = normalized.oneOf.map(normalizeSchema);
  }
  if (normalized.anyOf) {
    normalized.anyOf = normalized.anyOf.map(normalizeSchema);
  }
  if (normalized.allOf) {
    normalized.allOf = normalized.allOf.map(normalizeSchema);
  }

  return normalized;
}

export class OpenAPIImpl {
  private api: OpenAPI;

  constructor(api: OpenAPI) {
    this.api = api;
  }

  oasVersion(): string {
    if (this.api.swagger === "2.0") {
      return OAS2;
    } else if (this.api.openapi) {
      return OAS3;
    }
    return "";
  }

  resolveParameter(
    param: Parameter,
    visited: Set<string> = new Set(),
  ): Parameter {
    if (!param.$ref || !param.$ref.startsWith("#")) {
      return param;
    }
    if (visited.has(param.$ref)) {
      return param;
    }
    visited.add(param.$ref);

    let resolved = resolveJsonPointer(this.api, param.$ref) as
      | Parameter
      | undefined;
    if (!resolved) {
      const parts = param.$ref.split("/");
      const key = parts[parts.length - 1];
      resolved =
        this.oasVersion() === OAS2
          ? this.api.parameters?.[key]
          : this.api.components?.parameters?.[key];
    }
    if (!resolved) {
      return param;
    }
    return this.resolveParameter(resolved, visited);
  }

  async dereferenceSchema(schema: Schema): Promise<Schema> {
    return this.dereferenceSchemaInDoc(schema, this.api, "#root", new Set());
  }

  private async dereferenceSchemaInDoc(
    schema: Schema,
    doc: unknown,
    docKey: string,
    visited: Set<string>,
  ): Promise<Schema> {
    if (!schema.$ref) {
      return normalizeSchema(schema);
    }

    const ref = schema.$ref;
    if (ref.startsWith("http://") || ref.startsWith("https://")) {
      if (visited.has(ref)) {
        throw new Error(`circular schema reference ${ref}`);
      }
      visited.add(ref);

      const hashIndex = ref.indexOf("#");
      const baseURL = hashIndex === -1 ? ref : ref.slice(0, hashIndex);
      const fragment = hashIndex === -1 ? "" : ref.slice(hashIndex);

      const body = await readFileOrURL(baseURL);
      const externalDoc = (await parseYAML(body)) as unknown;

      let target: Schema | undefined;
      if (fragment) {
        target = resolveJsonPointer(externalDoc, fragment) as
          | Schema
          | undefined;
        if (!target) {
          throw new Error(`schema ${ref} not found`);
        }
      } else {
        target = externalDoc as Schema;
      }

      return this.dereferenceSchemaInDoc(target, externalDoc, baseURL, visited);
    }

    if (!ref.startsWith("#")) {
      throw new Error(`unsupported schema reference ${ref}`);
    }

    const cycleKey = `${docKey}:${ref}`;
    if (visited.has(cycleKey)) {
      throw new Error(`circular schema reference ${ref}`);
    }
    visited.add(cycleKey);

    let childSchema = resolveJsonPointer(doc, ref) as Schema | undefined;

    if (!childSchema && docKey === "#root") {
      const parts = ref.split("/");
      const key = parts[parts.length - 1];
      switch (this.oasVersion()) {
        case OAS2:
          childSchema = this.api.definitions?.[key];
          break;
        default:
          childSchema = this.api.components?.schemas?.[key];
          break;
      }
    }

    if (!childSchema) {
      throw new Error(`schema ${ref} not found`);
    }

    return this.dereferenceSchemaInDoc(childSchema, doc, docKey, visited);
  }

  getSchemaFromResponse(
    response: Response,
    contentType: string = ContentType,
  ): Schema | undefined {
    switch (this.oasVersion()) {
      case OAS2:
        return response.schema;
      default:
        return response.content?.[contentType]?.schema;
    }
  }

  getSchemaFromRequestBody(
    requestBody: RequestBody,
    contentType: string = ContentType,
  ): Schema | undefined {
    switch (this.oasVersion()) {
      case OAS2:
        return requestBody.schema;
      default:
        return requestBody.content?.[contentType]?.schema;
    }
  }
}

export async function fetchOpenAPI(pathOrURL: string): Promise<OpenAPI> {
  try {
    const body = await readFileOrURL(pathOrURL);
    return parseYAML(body);
  } catch (error) {
    throw new Error(
      `Failed to fetch or parse OpenAPI schema from ${pathOrURL}: ${error instanceof Error ? error.message : String(error)}`,
    );
  }
}

async function readFileOrURL(pathOrURL: string): Promise<string> {
  if (isURL(pathOrURL)) {
    const response = await fetch(pathOrURL);
    if (!response.ok) {
      throw new Error(`HTTP error! status: ${response.status}`);
    }
    return response.text();
  }

  // In Node.js environment
  if (typeof process !== "undefined" && process.versions?.node) {
    const fs = await import("fs/promises");
    return fs.readFile(pathOrURL, "utf-8");
  }

  throw new Error("File system access not available in this environment");
}

function isURL(str: string): boolean {
  try {
    const url = new URL(str);
    return url.protocol === "http:" || url.protocol === "https:";
  } catch {
    return false;
  }
}

async function parseYAML(yamlString: string): Promise<OpenAPI> {
  return yaml.load(yamlString) as OpenAPI;
}
