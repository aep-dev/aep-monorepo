import { API, Resource } from "./types.js";
import {
  convertToOpenAPI,
  generateParentPatternsWithParams,
} from "./openapi.js";

describe("convertToOpenAPI", () => {
  // Common example API used across tests
  const publisher: Resource = {
    singular: "publisher",
    plural: "publishers",
    parents: [],
    children: [],
    patternElems: [],
    schema: {
      type: "object",
      properties: {
        title: { type: "string" },
        id: { type: "string" },
      },
    },
    listMethod: {
      hasUnreachableResources: false,
      supportsFilter: false,
      supportsSkip: false,
    },
    getMethod: {},
    createMethod: {
      supportsUserSettableCreate: true,
    },
    customMethods: [],
  };

  const book: Resource = {
    singular: "book",
    plural: "books",
    parents: [publisher],
    patternElems: [],
    children: [],
    schema: {
      type: "object",
      properties: {
        name: { type: "string" },
        id: { type: "string" },
      },
    },
    listMethod: {
      hasUnreachableResources: true,
      supportsFilter: true,
      supportsSkip: true,
    },
    getMethod: {},
    createMethod: {
      supportsUserSettableCreate: true,
    },
    updateMethod: {},
    deleteMethod: {},
    customMethods: [
      {
        name: "archive",
        method: "POST",
        request: {
          type: "object",
          properties: {},
        },
        response: {
          type: "object",
          properties: {
            archived: { type: "boolean" },
          },
        },
      },
    ],
  };

  publisher.children = [book];

  const bookEdition: Resource = {
    singular: "book-edition",
    plural: "book-editions",
    parents: [book],
    patternElems: [],
    children: [],
    schema: {
      type: "object",
      properties: {
        date: { type: "string" },
      },
    },
    listMethod: {
      hasUnreachableResources: false,
      supportsFilter: false,
      supportsSkip: false,
    },
    getMethod: {},
    customMethods: [],
  };

  book.children = [bookEdition];

  const exampleAPI: API = {
    name: "Test API",
    serverURL: "https://api.example.com",
    contact: {
      name: "John Doe",
      email: "john.doe@example.com",
      url: "https://example.com",
    },
    schemas: {
      account: {
        type: "object",
      },
    },
    resources: {
      book: book,
      "book-edition": bookEdition,
      publisher: publisher,
    },
  };

  describe("Basic resource paths", () => {
    it("should convert API to OpenAPI format", async () => {
      const openAPI = convertToOpenAPI(exampleAPI);

      // Verify basic OpenAPI structure
      expect(openAPI.openapi).toBe("3.1.0");
      expect(openAPI.info.title).toBe(exampleAPI.name);
      expect(openAPI.servers).toBeDefined();
      expect(openAPI.servers![0].url).toBe(exampleAPI.serverURL);

      // Verify Contact information
      if (exampleAPI.contact == null) {
        throw new Error("Contact information is missing");
      }
      const { name, email, url } = exampleAPI.contact;
      expect(openAPI.info.contact).toEqual({ name, email, url });

      // Verify paths exist
      const expectedPaths = [
        "/publishers",
        "/publishers/{publisher}",
        "/publishers/{publisher}/books",
        "/publishers/{publisher}/books/{book}",
        "/publishers/{publisher}/books/{book}/editions",
        "/publishers/{publisher}/books/{book}/editions/{book-edition}",
      ];

      for (const path of expectedPaths) {
        expect(openAPI.paths[path]).toBeDefined();
      }

      // Verify schemas exist
      expect(openAPI.components).toBeDefined();
      for (const [, resource] of Object.entries(exampleAPI.resources)) {
        const schema = openAPI.components!.schemas[resource.singular];
        expect(schema).toBeDefined();
        expect(schema.type).toBe(resource.schema.type);
        expect(schema["x-aep-resource"]?.singular).toBe(resource.singular);
      }

      // Verify operations exist and have correct operationIds
      const expectedOperations = {
        "/publishers": {
          get: {
            operationId: "ListPublisher",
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
          },
          post: {
            operationId: "CreatePublisher",
          },
        },
        "/publishers/{publisher}": {
          get: {
            operationId: "GetPublisher",
            parameters: [
              {
                in: "path",
                name: "publisher",
                required: true,
                schema: { type: "string" },
              },
            ],
          },
        },
        "/publishers/{publisher}/books": {
          get: {
            operationId: "ListBook",
            parameters: [
              {
                in: "path",
                name: "publisher",
                required: true,
                schema: { type: "string" },
                "x-aep-resource-reference": { resource: "publisher" },
              },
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
              {
                name: "skip",
                in: "query",
                required: false,
                schema: { type: "integer" },
              },
              {
                name: "filter",
                in: "query",
                required: false,
                schema: { type: "string" },
              },
            ],
          },
          post: {
            operationId: "CreateBook",
            parameters: [
              {
                in: "path",
                name: "publisher",
                required: true,
                schema: { type: "string" },
                "x-aep-resource-reference": { resource: "publisher" },
              },
              {
                name: "id",
                in: "query",
                required: false,
                schema: { type: "string" },
              },
            ],
          },
        },
        "/publishers/{publisher}/books/{book}": {
          get: {
            operationId: "GetBook",
            parameters: [
              {
                in: "path",
                name: "publisher",
                required: true,
                schema: { type: "string" },
                "x-aep-resource-reference": {
                  resource: "publisher",
                },
              },
              {
                in: "path",
                name: "book",
                required: true,
                schema: { type: "string" },
              },
            ],
          },
          patch: {
            operationId: "UpdateBook",
            parameters: [
              {
                in: "path",
                name: "publisher",
                required: true,
                schema: { type: "string" },
                "x-aep-resource-reference": {
                  resource: "publisher",
                },
              },
              {
                in: "path",
                name: "book",
                required: true,
                schema: { type: "string" },
              },
            ],
            requestBody: {
              required: true,
              content: {
                "application/merge-patch+json": {
                  schema: { $ref: "#/components/schemas/book" },
                },
              },
            },
          },
          delete: {
            operationId: "DeleteBook",
            parameters: [
              {
                in: "path",
                name: "publisher",
                required: true,
                schema: { type: "string" },
                "x-aep-resource-reference": {
                  resource: "publisher",
                },
              },
              {
                in: "path",
                name: "book",
                required: true,
                schema: { type: "string" },
              },
              {
                in: "query",
                name: "force",
                required: false,
                schema: { type: "boolean" },
              },
            ],
          },
        },
        "/publishers/{publisher}/books/{book}:archive": {
          post: {
            operationId: ":ArchiveBook",
            parameters: [
              {
                in: "path",
                name: "publisher",
                required: true,
                schema: { type: "string" },
                "x-aep-resource-reference": {
                  resource: "publisher",
                },
              },
              {
                in: "path",
                name: "book",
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
                    properties: {},
                  },
                },
              },
            },
          },
        },
      };

      for (const [path, operations] of Object.entries(expectedOperations)) {
        const pathItem = openAPI.paths[path];
        expect(pathItem).toBeDefined();

        for (const [method, expectedOp] of Object.entries(operations)) {
          const actualOp = pathItem[method as keyof typeof pathItem];
          expect(actualOp).toBeDefined();
          if (!("operationId" in actualOp!)) {
            throw new Error(
              `operationId not found in actualOp for ${path} ${method}`,
            );
          }
          expect(actualOp!.operationId).toBe(expectedOp.operationId);

          if ("parameters" in expectedOp) {
            if (!("parameters" in actualOp!)) {
              throw new Error(
                `Expected 'parameters' in actualOp for ${path} ${method}`,
              );
            }
            console.log(path + " " + method);
            expect(actualOp!.parameters).toEqual(expectedOp.parameters);
          }

          if ("requestBody" in expectedOp) {
            if (!("requestBody" in actualOp!)) {
              throw new Error(
                `Expected 'requestBody' in actualOp for ${path} ${method}`,
              );
            }
            expect(actualOp!.requestBody).toEqual(expectedOp.requestBody);
          }
        }
      }
    });
  });

  describe("generateParentPatternsWithParams", () => {
    it("should handle pattern elements", () => {
      const resource: Resource = {
        singular: "table",
        plural: "tables",
        parents: [],
        children: [],
        patternElems: ["databases", "{database}", "tables", "{table}"],
        schema: { type: "object" },
        customMethods: [],
      };

      const [collection, pathParams] =
        generateParentPatternsWithParams(resource);

      expect(collection).toBe("/tables");
      expect(pathParams).toEqual([
        {
          pattern: "/databases/{database}",
          params: [
            {
              in: "path",
              name: "database",
              required: true,
              schema: { type: "string" },
            },
          ],
        },
      ]);
    });

    it("should handle pattern elements without nesting", () => {
      const resource: Resource = {
        singular: "database",
        plural: "databases",
        parents: [],
        children: [],
        patternElems: ["databases", "{database}"],
        schema: { type: "object" },
        customMethods: [],
      };

      const [collection, pathParams] =
        generateParentPatternsWithParams(resource);

      expect(collection).toBe("/databases");
      expect(pathParams).toEqual([
        {
          pattern: "",
          params: [],
        },
      ]);
    });

    it("should handle resources without pattern elements", () => {
      const resource: Resource = {
        singular: "table",
        plural: "tables",
        parents: [
          {
            singular: "database",
            plural: "databases",
            parents: [],
            children: [],
            patternElems: [],
            schema: { type: "object" },
            customMethods: [],
          },
        ],
        children: [],
        patternElems: [],
        schema: { type: "object" },
        customMethods: [],
      };

      const [collection, pathParams] =
        generateParentPatternsWithParams(resource);

      expect(collection).toBe("/tables");
      expect(pathParams).toEqual([
        {
          pattern: "/databases/{database}",
          params: [
            {
              in: "path",
              name: "database",
              required: true,
              schema: { type: "string" },
              "x-aep-resource-reference": { resource: "database" },
            },
          ],
        },
      ]);
    });

    it("should handle nested parent resources", () => {
      const resource: Resource = {
        singular: "table",
        plural: "tables",
        parents: [
          {
            singular: "database",
            plural: "databases",
            parents: [
              {
                singular: "account",
                plural: "accounts",
                parents: [],
                children: [],
                patternElems: [],
                schema: { type: "object" },
                customMethods: [],
              },
            ],
            children: [],
            patternElems: [],
            schema: { type: "object" },
            customMethods: [],
          },
        ],
        children: [],
        patternElems: [],
        schema: { type: "object" },
        customMethods: [],
      };

      const [collection, pathParams] =
        generateParentPatternsWithParams(resource);

      expect(collection).toBe("/tables");
      expect(pathParams).toEqual([
        {
          pattern: "/accounts/{account}/databases/{database}",
          params: [
            {
              in: "path",
              name: "account",
              required: true,
              schema: { type: "string" },
              "x-aep-resource-reference": { resource: "account" },
            },
            {
              in: "path",
              name: "database",
              required: true,
              schema: { type: "string" },
              "x-aep-resource-reference": { resource: "database" },
            },
          ],
        },
      ]);
    });
  });

  describe("Apply, LROs, safety parameters, and collection custom methods", () => {
    it("should emit PUT apply, LRO annotations, If-Match, request_id, order_by, and collection custom methods", () => {
      const job: Resource = {
        singular: "job",
        plural: "jobs",
        parents: [],
        children: [],
        patternElems: ["jobs", "{job_id}"],
        schema: {
          type: "object",
          properties: {
            etag: { type: "string" },
            title: { type: "string" },
          },
        },
        listMethod: {
          hasUnreachableResources: false,
          supportsFilter: true,
          supportsSkip: false,
          supportsOrderBy: true,
        },
        createMethod: {
          supportsUserSettableCreate: false,
          supportsRequestID: true,
          isLongRunning: true,
        },
        applyMethod: {
          isLongRunning: true,
          supportsIfMatch: true,
        },
        updateMethod: {
          isLongRunning: false,
          supportsIfMatch: true,
        },
        deleteMethod: {
          isLongRunning: true,
          supportsForce: true,
          supportsIfMatch: true,
        },
        customMethods: [
          {
            name: "batchGet",
            method: "GET",
            request: null,
            response: { type: "object" },
            isCollectionMethod: true,
          },
          {
            name: "run",
            method: "POST",
            request: { type: "object" },
            response: { type: "object" },
            isLongRunning: true,
          },
        ],
      };

      const oas = convertToOpenAPI({
        name: "jobs-api",
        serverURL: "https://jobs.example.com",
        contact: null,
        schemas: {},
        resources: { job },
      });

      const listParams = oas.paths["/jobs"].get?.parameters || [];
      expect(listParams.some((p) => p.name === "order_by")).toBe(true);

      const createOp = oas.paths["/jobs"].post!;
      expect(createOp.parameters?.some((p) => p.name === "request_id")).toBe(
        true,
      );
      expect(createOp["x-aep-long-running-operation"]).toBeDefined();

      const applyOp = oas.paths["/jobs/{job_id}"].put!;
      expect(applyOp.operationId).toBe("ApplyJob");
      expect(applyOp["x-aep-long-running-operation"]).toBeDefined();
      expect(applyOp.parameters?.some((p) => p.name === "If-Match")).toBe(true);

      const updateOp = oas.paths["/jobs/{job_id}"].patch!;
      expect(updateOp.parameters?.some((p) => p.name === "If-Match")).toBe(
        true,
      );

      const deleteOp = oas.paths["/jobs/{job_id}"].delete!;
      expect(deleteOp["x-aep-long-running-operation"]).toBeDefined();
      expect(deleteOp.parameters?.some((p) => p.name === "force")).toBe(true);
      expect(deleteOp.parameters?.some((p) => p.name === "If-Match")).toBe(
        true,
      );

      expect(oas.paths["/jobs:batchGet"].get).toBeDefined();
      expect(
        oas.paths["/jobs/{job_id}:run"].post?.["x-aep-long-running-operation"],
      ).toBeDefined();
    });

    it("should preserve per-pattern collection names and ID parameter names for multi-pattern resources", () => {
      const item: Resource = {
        singular: "book",
        plural: "books",
        parents: [],
        children: [],
        patternElems: ["orgs", "{org_id}", "books", "{book_id}"],
        patterns: [
          ["orgs", "{org_id}", "books", "{book_id}"],
          ["archives", "{archive_id}", "volumes", "{volume_id}"],
        ],
        schema: { type: "object" },
        listMethod: {
          hasUnreachableResources: false,
          supportsFilter: false,
          supportsSkip: false,
        },
        getMethod: {},
        customMethods: [
          {
            name: "batchGet",
            method: "GET",
            request: null,
            response: { type: "object" },
            isCollectionMethod: true,
          },
        ],
      };

      const oas = convertToOpenAPI({
        name: "multi-pattern-api",
        serverURL: "https://api.example.com",
        contact: null,
        schemas: {},
        resources: { book: item },
      });

      expect(oas.paths["/orgs/{org_id}/books"]).toBeDefined();
      expect(oas.paths["/orgs/{org_id}/books/{book_id}"]).toBeDefined();
      expect(oas.paths["/orgs/{org_id}/books:batchGet"]).toBeDefined();
      expect(oas.paths["/archives/{archive_id}/volumes"]).toBeDefined();
      expect(
        oas.paths["/archives/{archive_id}/volumes/{volume_id}"],
      ).toBeDefined();
      expect(
        oas.paths["/archives/{archive_id}/volumes:batchGet"],
      ).toBeDefined();

      const volumeGetParams =
        oas.paths["/archives/{archive_id}/volumes/{volume_id}"].get
          ?.parameters || [];
      expect(volumeGetParams.map((p) => p.name)).toEqual([
        "archive_id",
        "volume_id",
      ]);

      expect(
        oas.components?.schemas["book"]["x-aep-resource"]?.patterns,
      ).toEqual([
        "orgs/{org_id}/books/{book_id}",
        "archives/{archive_id}/volumes/{volume_id}",
      ]);
    });
  });
});
