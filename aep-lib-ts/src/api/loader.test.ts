import { loadAPIFromJson } from "./loader.js";
import {
  AEP_OPERATION_REF,
  operationResourceWithDefaults,
  operationSchema,
} from "./operation.js";

describe("loadAPIFromJson", () => {
  it("adds readOnly path property and wires parent-child relationships", () => {
    const json = JSON.stringify({
      name: "bookstore",
      serverURL: "https://api.example.com",
      resources: {
        publisher: {
          singular: "publisher",
          plural: "publishers",
          parents: [],
          schema: {
            type: "object",
            properties: {
              title: { type: "string" },
            },
          },
        },
        book: {
          singular: "book",
          plural: "books",
          parents: ["publisher"],
          schema: {
            type: "object",
            properties: {
              isbn: { type: "string" },
            },
          },
        },
      },
    });

    const api = loadAPIFromJson(json);
    const publisher = api.resources["publisher"];
    const book = api.resources["book"];

    expect(publisher.schema.properties?.path.readOnly).toBe(true);
    expect(publisher.schema.properties?.path.type).toBe("string");
    expect(book.schema.properties?.path.readOnly).toBe(true);
    expect(book.parents).toEqual([publisher]);
    expect(publisher.children).toEqual([book]);
  });

  it("rejects invalid resource names and unknown parents", () => {
    expect(() =>
      loadAPIFromJson(
        JSON.stringify({
          resources: {
            BadName: {
              singular: "BadName",
              plural: "BadNames",
            },
          },
        }),
      ),
    ).toThrow(/does not match the regex/);

    expect(() =>
      loadAPIFromJson(
        JSON.stringify({
          resources: {
            book: {
              singular: "book",
              plural: "books",
              parents: ["missing-parent"],
            },
          },
        }),
      ),
    ).toThrow(/parent resource missing-parent not found/);
  });
});

describe("operation helpers", () => {
  it("builds standard AEP operation schema and resource", () => {
    expect(AEP_OPERATION_REF).toBe(
      "https://aep.dev/json-schema/type/operation.json",
    );
    const schema = operationSchema();
    expect(schema["x-aep-proto-message-name"]).toBe("aep.api.Operation");
    expect(schema.required).toEqual(["path", "done"]);
    for (const reqField of schema.required || []) {
      expect(schema.properties?.[reqField]).toBeDefined();
    }
    expect(schema.properties?.done.type).toBe("boolean");

    const opRes = operationResourceWithDefaults();
    expect(opRes.singular).toBe("operation");
    expect(opRes.plural).toBe("operations");
    expect(opRes.getMethod).toBeDefined();
  });
});
