import {
  OpenAPI,
  OAS2,
  OAS3,
  ContentType,
  Schema,
  Response,
  RequestBody,
} from "./types.js";

import yaml from "js-yaml";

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

  async dereferenceSchema(schema: Schema): Promise<Schema> {
    if (schema.$ref) {
      if (
        schema.$ref.startsWith("http://") ||
        schema.$ref.startsWith("https://")
      ) {
        const body = await readFileOrURL(schema.$ref);
        const refSchema = (await parseYAML(body)) as unknown as Schema;
        return this.dereferenceSchema(refSchema);
      }
      if (!schema.$ref.startsWith("#")) {
        throw new Error(`unsupported schema reference ${schema.$ref}`);
      }
      const parts = schema.$ref.split("/");
      const key = parts[parts.length - 1];
      let childSchema: Schema | undefined;

      switch (this.oasVersion()) {
        case OAS2:
          childSchema = this.api.definitions?.[key];
          if (!childSchema) {
            throw new Error(`schema ${schema.$ref} not found`);
          }
          break;
        default:
          childSchema = this.api.components?.schemas[key];
          if (!childSchema) {
            throw new Error(`schema ${schema.$ref} not found`);
          }
      }
      return this.dereferenceSchema(childSchema);
    }
    return normalizeSchema(schema);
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
