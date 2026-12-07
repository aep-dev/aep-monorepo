import type { Schema } from "../openapi/types.js";
import type { CustomMethod, Resource } from "./types.js";

export const AEP_OPERATION_REF =
  "https://aep.dev/json-schema/type/operation.json";

export function operationSchema(): Schema {
  return {
    type: "object",
    "x-aep-proto-message-name": "aep.api.Operation",
    required: ["name", "done"],
    properties: {
      path: {
        type: "string",
        description:
          "The server-assigned path of the operation, which is unique within the service.",
      },
      metadata: {
        type: "object",
        description: "Service-specific metadata associated with the operation.",
        additionalProperties: true,
      },
      done: {
        type: "boolean",
        description:
          "If the value is false, it means the operation is still in progress. If true, the operation is completed.",
      },
      error: {
        $ref: "https://aep.dev/json-schema/type/problems.json",
      },
      response: {
        type: "object",
        description: "The normal response of the operation in case of success.",
        additionalProperties: true,
      },
    },
  };
}

export interface OperationMethods {
  getMethod?: Resource["getMethod"];
  listMethod?: Resource["listMethod"];
  applyMethod?: Resource["applyMethod"];
  createMethod?: Resource["createMethod"];
  updateMethod?: Resource["updateMethod"];
  deleteMethod?: Resource["deleteMethod"];
}

export function operationResource(
  methods: OperationMethods,
  customMethods: CustomMethod[] = [],
): Resource {
  return {
    singular: "operation",
    plural: "operations",
    parents: [],
    children: [],
    patternElems: ["operations", "{operation}"],
    patterns: [["operations", "{operation}"]],
    schema: operationSchema(),
    ...methods,
    customMethods,
  };
}

export function operationResourceWithDefaults(): Resource {
  return operationResource({ getMethod: {} }, []);
}
