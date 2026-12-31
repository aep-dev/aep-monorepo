import { API } from "./types.js";
import { OpenAPI } from "../openapi/types.js";
import { APIClient } from "./api.js";

const basicOpenAPI: OpenAPI = {
  openapi: "3.1.0",
  info: {
    title: "Test API",
    version: "version not set",
    description: "An API for Test API",
    contact: {
      name: "John Doe",
      email: "john.doe@example.com",
      url: "https://example.com",
    },
  },
  servers: [{ url: "https://api.example.com" }],
  paths: {
    "/widgets": {
      get: {
        operationId: "ListWidget",
        parameters: [
          {
            in: "query",
            name: "maxPageSize",
            required: false,
            schema: { type: "integer" },
          },
          {
            in: "query",
            name: "pageToken",
            required: false,
            schema: { type: "string" },
          },
        ],
        responses: {
          "200": {
            description: "Successful response",
            content: {
              "application/json": {
                schema: {
                  properties: {
                    results: {
                      type: "array",
                      items: {
                        $ref: "#/components/schemas/Widget",
                      },
                    },
                  },
                },
              },
            },
          },
        },
      },
      post: {
        operationId: "CreateWidget",
        responses: {
          "200": {
            description: "Successful response",
            content: {
              "application/json": {
                schema: {
                  $ref: "#/components/schemas/Widget",
                },
              },
            },
          },
        },
      },
    },
    "/widgets/{widget}": {
      get: {
        operationId: "GetWidget",
        parameters: [
          {
            in: "path",
            name: "widget",
            required: true,
            schema: { type: "string" },
          },
        ],
        responses: {
          "200": {
            description: "Successful response",
            content: {
              "application/json": {
                schema: {
                  $ref: "#/components/schemas/Widget",
                },
              },
            },
          },
        },
      },
      delete: {
        operationId: "DeleteWidget",
        parameters: [
          {
            in: "path",
            name: "widget",
            required: true,
            schema: { type: "string" },
          },
        ],
        responses: {
          "204": {
            description: "Successful response",
          },
        },
      },
      patch: {
        operationId: "UpdateWidget",
        parameters: [
          {
            in: "path",
            name: "widget",
            required: true,
            schema: { type: "string" },
          },
        ],
        responses: {
          "200": {
            description: "Successful response",
            content: {
              "application/json": {
                schema: {
                  $ref: "#/components/schemas/Widget",
                },
              },
            },
          },
        },
      },
    },
    "/widgets/{widget}:start": {
      post: {
        operationId: ":StartWidget",
        parameters: [
          {
            in: "path",
            name: "widget",
            required: true,
            schema: { type: "string" },
          },
        ],
        requestBody: {
          required: true,
          content: {
            "application/json": {
              schema: {
                type: "object",
                properties: {
                  foo: { type: "string" },
                  bar: { type: "integer" },
                  baz: {
                    type: "array",
                    items: {
                      type: "boolean",
                    },
                  },
                },
              },
            },
          },
        },
        responses: {
          "200": {
            description: "Successful response",
            content: {
              "application/json": {
                schema: {
                  $ref: "#/components/schemas/Widget",
                },
              },
            },
          },
        },
      },
    },
    "/widgets/{widget}:stop": {
      post: {
        operationId: ":StopWidget",
        parameters: [
          {
            in: "path",
            name: "widget",
            required: true,
            schema: { type: "string" },
          },
        ],
        requestBody: {
          required: true,
          content: {
            "application/json": {
              schema: {
                $ref: "#/components/schemas/Widget",
              },
            },
          },
        },
        responses: {
          "200": {
            description: "Successful response",
            content: {
              "application/json": {
                schema: {
                  $ref: "#/components/schemas/Widget",
                },
              },
            },
          },
        },
      },
    },
  },
  components: {
    schemas: {
      Widget: {
        type: "object",
        properties: {
          name: { type: "string" },
        },
      },
      Account: {
        type: "object",
        properties: {
          title: { type: "string" },
        },
      },
    },
  },
};

describe("APIClient", () => {
  describe("fromOpenAPI", () => {
    it("should handle basic resource with CRUD operations", async () => {
      const client = await APIClient.fromOpenAPI(basicOpenAPI);
      const api = (client as unknown as { api: API }).api;

      expect(api.serverURL).toBe("https://api.example.com");

      const widget = api.resources["widget"];
      expect(widget).toBeDefined();
      expect(widget.patternElems).toEqual(["widgets", "{widget}"]);
      expect(widget.getMethod).toBeDefined();
      expect(widget.listMethod).toBeDefined();
      expect(widget.createMethod).toBeDefined();
      if (widget.createMethod) {
        expect(widget.createMethod.supportsUserSettableCreate).toBeFalsy();
      }
      expect(widget.updateMethod).toBeDefined();
      expect(widget.deleteMethod).toBeDefined();
    });

    it("should handle non-resource schemas", async () => {
      const client = await APIClient.fromOpenAPI(basicOpenAPI);
      const api = (client as unknown as { api: API }).api;
      expect(api.schemas["Account"]).toBeDefined();
    });

    it("should handle server URL override", async () => {
      const client = await APIClient.fromOpenAPI(
        basicOpenAPI,
        "https://override.example.com",
      );
      const api = (client as unknown as { api: API }).api;
      expect(api.serverURL).toBe("https://override.example.com");
    });

    it("should handle resource with x-aep-resource annotation", async () => {
      const openAPI: OpenAPI = {
        openapi: "3.1.0",
        info: {
          title: "Test API",
          version: "version not set",
          description: "Test API",
        },
        servers: [{ url: "https://api.example.com" }],
        paths: {
          "/widgets/{widget}": {
            get: {
              operationId: "GetWidget",
              parameters: [
                {
                  in: "path",
                  name: "widget",
                  required: true,
                  schema: { type: "string" },
                },
              ],
              responses: {
                "200": {
                  description: "Successful response",
                  content: {
                    "application/json": {
                      schema: {
                        $ref: "#/components/schemas/widget",
                      },
                    },
                  },
                },
              },
            },
          },
        },
        components: {
          schemas: {
            widget: {
              type: "object",
              properties: {
                name: { type: "string" },
              },
              "x-aep-resource": {
                singular: "widget",
                plural: "widgets",
                patterns: ["/widgets/{widget}"],
                parents: [],
              },
            },
          },
        },
      };

      const client = await APIClient.fromOpenAPI(openAPI);
      const api = (client as unknown as { api: API }).api;
      const widget = api.resources["widget"];
      expect(widget).toBeDefined();
      expect(widget.singular).toBe("widget");
      expect(widget.patternElems).toEqual(["widgets", "{widget}"]);
    });

    it("should handle missing server URL", async () => {
      const invalidOpenAPI: OpenAPI = {
        openapi: "3.1.0",
        info: {
          title: "Test API",
          version: "version not set",
          description: "Test API",
        },
        servers: [],
        paths: {},
        components: {
          schemas: {},
        },
      };

      await expect(APIClient.fromOpenAPI(invalidOpenAPI)).rejects.toThrow(
        "No server URL found in openapi, and none was provided",
      );
    });

    it("should handle resource with user-settable create ID", async () => {
      const openAPI: OpenAPI = {
        openapi: "3.1.0",
        servers: [{ url: "https://api.example.com" }],
        info: {
          title: "Test API",
          version: "version not set",
          description: "Test API",
        },
        paths: {
          "/widgets": {
            post: {
              operationId: "CreateWidget",
              parameters: [
                {
                  in: "query",
                  name: "id",
                  required: false,
                  schema: { type: "string" },
                },
              ],
              responses: {
                "200": {
                  description: "Successful response",
                  content: {
                    "application/json": {
                      schema: {
                        $ref: "#/components/schemas/Widget",
                      },
                    },
                  },
                },
              },
            },
          },
        },
        components: {
          schemas: {
            Widget: {
              type: "object",
            },
          },
        },
      };

      const client = await APIClient.fromOpenAPI(openAPI);
      const api = (client as unknown as { api: API }).api;
      const widget = api.resources["widget"];
      expect(widget).toBeDefined();
      expect(widget.createMethod?.supportsUserSettableCreate).toBeTruthy();
    });

    it("should handle contact information", async () => {
      const client = await APIClient.fromOpenAPI(basicOpenAPI);
      const api = (client as unknown as { api: API }).api;
      expect(api.contact).toBeDefined();
      expect(api.contact?.name).toBe("John Doe");
      expect(api.contact?.email).toBe("john.doe@example.com");
      expect(api.contact?.url).toBe("https://example.com");
    });
    it("should handle create method with 201 response", async () => {
      const openAPI: OpenAPI = {
        openapi: "3.1.0",
        servers: [{ url: "https://api.example.com" }],
        info: { title: "Test API", version: "1.0.0", description: "Test API" },
        paths: {
          "/widgets": {
            post: {
              operationId: "CreateWidget",
              responses: {
                "201": {
                  description: "Created",
                  content: {
                    "application/json": {
                      schema: { $ref: "#/components/schemas/Widget" },
                    },
                  },
                },
              },
            },
          },
        },
        components: {
          schemas: {
            Widget: { type: "object" },
          },
        },
      };

      const client = await APIClient.fromOpenAPI(openAPI);
      const api = (client as unknown as { api: API }).api;
      const widget = api.resources["widget"];
      expect(widget).toBeDefined();
      expect(widget.createMethod).toBeDefined();
    });

    it("should parse ETag, request_id, If-Match, force, Apply, and List metadata", async () => {
      const openAPI: OpenAPI = {
        openapi: "3.1.0",
        servers: [{ url: "https://api.example.com" }],
        info: { title: "Test API", version: "1.0.0", description: "Test API" },
        paths: {
          "/widgets": {
            get: {
              parameters: [
                { in: "query", name: "filter", schema: { type: "string" } },
                { in: "query", name: "order_by", schema: { type: "string" } },
                { in: "query", name: "skip", schema: { type: "integer" } },
              ],
              responses: {
                "200": {
                  content: {
                    "application/json": {
                      schema: {
                        type: "object",
                        properties: {
                          unreachable: {
                            type: "array",
                            items: { type: "string" },
                          },
                          results: {
                            type: "array",
                            items: { $ref: "#/components/schemas/Widget" },
                          },
                          next_page_token: { type: "string" },
                        },
                      },
                    },
                  },
                },
              },
            },
            post: {
              parameters: [
                { in: "query", name: "id", schema: { type: "string" } },
                { in: "query", name: "request_id", schema: { type: "string" } },
              ],
              responses: {
                "201": {
                  content: {
                    "application/json": {
                      schema: { $ref: "#/components/schemas/Widget" },
                    },
                  },
                },
              },
            },
          },
          "/widgets/{widget_id}": {
            get: {
              responses: {
                "200": {
                  content: {
                    "application/json": {
                      schema: { $ref: "#/components/schemas/Widget" },
                    },
                  },
                },
              },
            },
            patch: {
              parameters: [
                { in: "header", name: "If-Match", schema: { type: "string" } },
              ],
              responses: {
                "200": {
                  content: {
                    "application/json": {
                      schema: { $ref: "#/components/schemas/Widget" },
                    },
                  },
                },
              },
            },
            put: {
              parameters: [
                { in: "header", name: "If-Match", schema: { type: "string" } },
              ],
              responses: {
                "200": {
                  content: {
                    "application/json": {
                      schema: { $ref: "#/components/schemas/Widget" },
                    },
                  },
                },
              },
            },
            delete: {
              parameters: [
                { in: "query", name: "force", schema: { type: "boolean" } },
                { in: "header", name: "If-Match", schema: { type: "string" } },
              ],
              responses: {
                "204": { description: "Deleted" },
              },
            },
          },
        },
        components: {
          schemas: {
            Widget: {
              type: "object",
              properties: {
                path: { type: "string", readOnly: true },
                etag: { type: "string" },
                secret: { type: ["string", "null"], writeOnly: true },
              },
            },
          },
        },
      };

      const client = await APIClient.fromOpenAPI(openAPI);
      const widget = client.getResource("widget");
      expect(widget.hasETag).toBe(true);
      expect(widget.plural).toBe("widgets");
      expect(widget.schema.properties?.secret.type).toBe("string");
      expect(widget.schema.properties?.secret.nullable).toBe(true);
      expect(widget.schema.properties?.secret.writeOnly).toBe(true);

      expect(widget.createMethod?.supportsUserSettableCreate).toBe(true);
      expect(widget.createMethod?.supportsRequestID).toBe(true);
      expect(widget.createMethod?.isLongRunning).toBe(false);

      expect(widget.listMethod?.itemsField).toBe("results");
      expect(widget.listMethod?.nextPageTokenField).toBe("next_page_token");
      expect(widget.listMethod?.hasUnreachableResources).toBe(true);
      expect(widget.listMethod?.supportsFilter).toBe(true);
      expect(widget.listMethod?.supportsOrderBy).toBe(true);
      expect(widget.listMethod?.supportsSkip).toBe(true);

      expect(widget.updateMethod?.supportsIfMatch).toBe(true);
      expect(widget.applyMethod?.supportsIfMatch).toBe(true);
      expect(widget.applyMethod?.isLongRunning).toBe(false);
      expect(widget.deleteMethod?.supportsForce).toBe(true);
      expect(widget.deleteMethod?.supportsIfMatch).toBe(true);
    });

    it("should parse LROs on standard and custom methods", async () => {
      const openAPI: OpenAPI = {
        openapi: "3.1.0",
        servers: [{ url: "https://api.example.com" }],
        info: { title: "LRO API", version: "1.0.0", description: "" },
        paths: {
          "/jobs": {
            post: {
              "x-aep-long-running-operation": {
                response: { schema: { $ref: "#/components/schemas/Job" } },
              },
              responses: {
                "200": {
                  content: {
                    "application/json": {
                      schema: { type: "object" },
                    },
                  },
                },
              },
            },
          },
          "/jobs/{job_id}": {
            delete: {
              "x-aep-long-running-operation": {
                response: { schema: { $ref: "#/components/schemas/Job" } },
              },
              responses: {
                "200": { description: "Operation" },
              },
            },
          },
          "/jobs/{job_id}:run": {
            post: {
              "x-aep-long-running-operation": {
                response: { schema: { $ref: "#/components/schemas/Job" } },
              },
              responses: {
                "200": {
                  content: {
                    "application/json": {
                      schema: { type: "object" },
                    },
                  },
                },
              },
            },
          },
        },
        components: {
          schemas: {
            Job: {
              type: "object",
              properties: { state: { type: "string" } },
            },
          },
        },
      };

      const client = await APIClient.fromOpenAPI(openAPI);
      const job = client.getResource("job");
      expect(job.createMethod?.isLongRunning).toBe(true);
      expect(job.deleteMethod?.isLongRunning).toBe(true);
      expect(job.customMethods).toHaveLength(1);
      expect(job.customMethods[0].name).toBe("run");
      expect(job.customMethods[0].isLongRunning).toBe(true);
      expect(job.customMethods[0].request).toBeNull();
    });

    it("should handle multi-pattern resources and collection-level custom methods", async () => {
      const { getPatterns, getPattern } = await import("./resource.js");
      const { convertToOpenAPI } = await import("./openapi.js");

      const openAPI: OpenAPI = {
        openapi: "3.1.0",
        servers: [{ url: "https://api.example.com" }],
        info: { title: "Multi API", version: "1.0.0", description: "" },
        paths: {
          "/orgs/{org_id}/books/{book_id}": {
            get: {
              responses: {
                "200": {
                  content: {
                    "application/json": {
                      schema: { $ref: "#/components/schemas/book" },
                    },
                  },
                },
              },
            },
          },
          "/users/{user_id}/books/{book_id}": {
            get: {
              responses: {
                "200": {
                  content: {
                    "application/json": {
                      schema: { $ref: "#/components/schemas/book" },
                    },
                  },
                },
              },
            },
          },
          "/users/{user_id}/books/{book_id}:archive": {
            post: {
              requestBody: {
                required: true,
                content: {
                  "application/json": { schema: { type: "object" } },
                },
              },
              responses: {
                "200": {
                  content: {
                    "application/json": { schema: { type: "object" } },
                  },
                },
              },
            },
          },
          "/orgs/{org_id}/books:batchGet": {
            get: {
              responses: {
                "200": {
                  content: {
                    "application/json": { schema: { type: "object" } },
                  },
                },
              },
            },
          },
        },
        components: {
          schemas: {
            org: {
              type: "object",
              "x-aep-resource": {
                singular: "org",
                plural: "orgs",
                patterns: ["/orgs/{org_id}"],
              },
            },
            user: {
              type: "object",
              "x-aep-resource": {
                singular: "user",
                plural: "users",
                patterns: ["/users/{user_id}"],
              },
            },
            book: {
              type: "object",
              "x-aep-resource": {
                singular: "book",
                plural: "books",
                parents: ["org", "user"],
                patterns: [
                  "/orgs/{org_id}/books/{book_id}",
                  "/users/{user_id}/books/{book_id}",
                ],
              },
            },
          },
        },
      };

      const client = await APIClient.fromOpenAPI(openAPI);
      const api = (client as unknown as { api: API }).api;
      const book = client.getResource("book");

      expect(getPatterns(book)).toEqual([
        "orgs/{org_id}/books/{book_id}",
        "users/{user_id}/books/{book_id}",
      ]);
      expect(getPattern(book)).toBe("orgs/{org_id}/books/{book_id}");

      const org = client.getResource("org");
      expect(org.children).toEqual([book]);

      expect(book.customMethods).toHaveLength(2);
      const archive = book.customMethods.find((c) => c.name === "archive");
      const batchGet = book.customMethods.find((c) => c.name === "batchGet");
      expect(archive?.isCollectionMethod).toBe(false);
      expect(batchGet?.isCollectionMethod).toBe(true);
      expect(batchGet?.method).toBe("GET");

      const rt = convertToOpenAPI(api);
      expect(rt.paths["/orgs/{org_id}/books/{book_id}"]).toBeDefined();
      expect(rt.paths["/users/{user_id}/books/{book_id}"]).toBeDefined();
      expect(rt.paths["/orgs/{org_id}/books:batchGet"]).toBeDefined();
      expect(rt.paths["/users/{user_id}/books:batchGet"]).toBeDefined();
    });

    it("should parse OpenAPI 2.0 (Swagger) definitions and preserve non-resource schemas", async () => {
      const swagger: OpenAPI = {
        swagger: "2.0",
        info: { title: "Legacy API", version: "1.0", description: "" },
        paths: {
          "/books/{book_id}": {
            get: {
              responses: {
                "200": {
                  schema: { $ref: "#/definitions/Book" },
                },
              },
            },
          },
        },
        definitions: {
          Book: {
            type: "object",
            properties: { title: { type: "string" } },
          },
          AuthorMetadata: {
            type: "object",
            properties: { bio: { type: "string" } },
          },
        },
      };

      const client = await APIClient.fromOpenAPI(
        swagger,
        "https://legacy.example.com",
      );
      const api = (client as unknown as { api: API }).api;
      expect(client.getResource("book").getMethod).toBeDefined();
      expect(api.schemas["AuthorMetadata"]).toBeDefined();
      expect(api.schemas["AuthorMetadata"].properties?.bio.type).toBe("string");
    });

    it("should resolve shared $ref parameters on standard methods", async () => {
      const openAPI: OpenAPI = {
        openapi: "3.1.0",
        servers: [{ url: "https://api.example.com" }],
        info: { title: "Shared Params API", version: "1.0.0", description: "" },
        paths: {
          "/widgets": {
            get: {
              parameters: [
                { $ref: "#/components/parameters/Filter" },
                { $ref: "#/components/parameters/OrderBy" },
                { $ref: "#/components/parameters/Skip" },
              ],
              responses: {
                "200": {
                  content: {
                    "application/json": {
                      schema: {
                        type: "object",
                        properties: {
                          results: {
                            type: "array",
                            items: { $ref: "#/components/schemas/Widget" },
                          },
                        },
                      },
                    },
                  },
                },
              },
            },
            post: {
              parameters: [
                { $ref: "#/components/parameters/Id" },
                { $ref: "#/components/parameters/RequestId" },
              ],
              responses: {
                "201": {
                  content: {
                    "application/json": {
                      schema: { $ref: "#/components/schemas/Widget" },
                    },
                  },
                },
              },
            },
          },
          "/widgets/{widget_id}": {
            patch: {
              parameters: [{ $ref: "#/components/parameters/IfMatch" }],
              responses: {
                "200": {
                  content: {
                    "application/json": {
                      schema: { $ref: "#/components/schemas/Widget" },
                    },
                  },
                },
              },
            },
            put: {
              parameters: [{ $ref: "#/components/parameters/IfMatch" }],
              responses: {
                "200": {
                  content: {
                    "application/json": {
                      schema: { $ref: "#/components/schemas/Widget" },
                    },
                  },
                },
              },
            },
            delete: {
              parameters: [
                { $ref: "#/components/parameters/Force" },
                { $ref: "#/components/parameters/IfMatch" },
              ],
              responses: {
                "204": { description: "Deleted" },
              },
            },
          },
        },
        components: {
          schemas: {
            Widget: { type: "object" },
          },
          parameters: {
            Filter: { in: "query", name: "filter", schema: { type: "string" } },
            OrderBy: {
              in: "query",
              name: "order_by",
              schema: { type: "string" },
            },
            Skip: { in: "query", name: "skip", schema: { type: "integer" } },
            Id: { in: "query", name: "id", schema: { type: "string" } },
            RequestId: {
              in: "query",
              name: "request_id",
              schema: { type: "string" },
            },
            Force: { in: "query", name: "force", schema: { type: "boolean" } },
            IfMatch: {
              in: "header",
              name: "If-Match",
              schema: { type: "string" },
            },
          },
        },
      };

      const client = await APIClient.fromOpenAPI(openAPI);
      const widget = client.getResource("widget");
      expect(widget.listMethod?.supportsFilter).toBe(true);
      expect(widget.listMethod?.supportsOrderBy).toBe(true);
      expect(widget.listMethod?.supportsSkip).toBe(true);
      expect(widget.createMethod?.supportsUserSettableCreate).toBe(true);
      expect(widget.createMethod?.supportsRequestID).toBe(true);
      expect(widget.updateMethod?.supportsIfMatch).toBe(true);
      expect(widget.applyMethod?.supportsIfMatch).toBe(true);
      expect(widget.deleteMethod?.supportsForce).toBe(true);
      expect(widget.deleteMethod?.supportsIfMatch).toBe(true);
    });
  });
});
