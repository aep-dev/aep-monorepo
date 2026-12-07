import { JSON_MERGE_PATCH, OAS2, OAS3, OpenAPI, Schema } from "./types.js";
import { OpenAPIImpl, normalizeSchema } from "./openapi.js";

describe("OpenAPI 3.x types and utilities", () => {
  describe("normalizeSchema", () => {
    it("normalizes OpenAPI 3.1 nullable type arrays recursively", () => {
      const schema: Schema = {
        type: "object",
        properties: {
          title: { type: ["string", "null"] },
          tags: {
            type: ["array", "null"],
            items: { type: ["string", "null"] },
          },
          secret: {
            type: "string",
            writeOnly: true,
            minLength: 8,
            maxLength: 128,
            pattern: "^[a-zA-Z0-9]+$",
          },
          choice: {
            oneOf: [
              { type: ["integer", "null"], minimum: 0, maximum: 100 },
              { type: "boolean", default: false },
            ],
            discriminator: {
              propertyName: "kind",
              mapping: { num: "#/components/schemas/Num" },
            },
          },
          extra: {
            type: "object",
            additionalProperties: { type: ["number", "null"] },
          },
        },
      };

      const normalized = normalizeSchema(schema);
      expect(normalized.type).toBe("object");
      expect(normalized.properties?.title.type).toBe("string");
      expect(normalized.properties?.title.nullable).toBe(true);
      expect(normalized.properties?.tags.type).toBe("array");
      expect(normalized.properties?.tags.nullable).toBe(true);
      expect(normalized.properties?.tags.items?.type).toBe("string");
      expect(normalized.properties?.tags.items?.nullable).toBe(true);
      expect(normalized.properties?.secret.writeOnly).toBe(true);
      expect(normalized.properties?.secret.minLength).toBe(8);
      expect(normalized.properties?.choice.oneOf?.[0].type).toBe("integer");
      expect(normalized.properties?.choice.oneOf?.[0].nullable).toBe(true);
      expect(normalized.properties?.choice.discriminator?.propertyName).toBe(
        "kind",
      );
      expect(
        (normalized.properties?.extra.additionalProperties as Schema).type,
      ).toBe("number");
      expect(
        (normalized.properties?.extra.additionalProperties as Schema).nullable,
      ).toBe(true);
    });
  });

  describe("OpenAPIImpl", () => {
    it("detects OAS2 vs OAS3 versions", () => {
      const oas2: OpenAPI = {
        swagger: "2.0",
        info: { title: "v2", description: "", version: "1.0" },
        paths: {},
      };
      const oas3: OpenAPI = {
        openapi: "3.1.0",
        info: { title: "v3", description: "", version: "1.0" },
        paths: {},
      };

      expect(new OpenAPIImpl(oas2).oasVersion()).toBe(OAS2);
      expect(new OpenAPIImpl(oas3).oasVersion()).toBe(OAS3);
    });

    it("supports custom contentType (application/merge-patch+json) and security schemes", async () => {
      const spec: OpenAPI = {
        openapi: "3.1.0",
        info: { title: "Secure API", description: "", version: "1.0" },
        security: [{ oauth2: ["books:write"] }],
        paths: {
          "/books/{book_id}": {
            patch: {
              tags: ["books"],
              deprecated: false,
              requestBody: {
                required: true,
                content: {
                  [JSON_MERGE_PATCH]: {
                    schema: { $ref: "#/components/schemas/Book" },
                  },
                },
              },
              responses: {
                "200": {
                  description: "ok",
                  content: {
                    [JSON_MERGE_PATCH]: {
                      schema: { $ref: "#/components/schemas/Book" },
                    },
                  },
                },
              },
              "x-aep-long-running-operation": {
                response: { schema: { $ref: "#/components/schemas/Book" } },
                metadata: { schema: { type: "object" } },
              },
            },
          },
        },
        components: {
          schemas: {
            Book: {
              type: "object",
              properties: {
                title: {
                  type: ["string", "null"],
                  "x-aep-field": {
                    behavior: ["REQUIRED"],
                    field_number: 1,
                  },
                },
              },
            },
          },
          securitySchemes: {
            oauth2: {
              type: "oauth2",
              flows: {
                authorizationCode: {
                  authorizationUrl: "https://auth.example.com/authorize",
                  tokenUrl: "https://auth.example.com/token",
                  scopes: { "books:write": "Write books" },
                },
              },
            },
          },
        },
      };

      const impl = new OpenAPIImpl(spec);
      const patchOp = spec.paths["/books/{book_id}"].patch!;
      const reqSchema = impl.getSchemaFromRequestBody(
        patchOp.requestBody!,
        JSON_MERGE_PATCH,
      );
      expect(reqSchema?.$ref).toBe("#/components/schemas/Book");

      const respSchema = impl.getSchemaFromResponse(
        patchOp.responses!["200"],
        JSON_MERGE_PATCH,
      );
      const resolved = await impl.dereferenceSchema(respSchema!);
      expect(resolved.properties?.title.type).toBe("string");
      expect(resolved.properties?.title.nullable).toBe(true);
      expect(resolved.properties?.title["x-aep-field"]?.behavior).toEqual([
        "REQUIRED",
      ]);
      expect(spec.components?.securitySchemes?.oauth2.type).toBe("oauth2");
    });
  });
});
