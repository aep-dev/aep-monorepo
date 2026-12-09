import { API, PathWithParams, Resource } from "./types.js";
import {
  OpenAPI,
  PathItem,
  Schema,
  Operation,
  RequestBody,
  Parameter,
  Response,
} from "../openapi/types.js";
import { allPatternElems, collectionName } from "./resource.js";
import { AEP_OPERATION_REF } from "./operation.js";
import {
  FIELD_FORCE_NAME,
  FIELD_ORDER_BY_NAME,
  FIELD_REQUEST_ID_NAME,
  HEADER_IF_MATCH_NAME,
} from "../constants/constants.js";
import { kebabToPascalCase } from "../cases/cases.js";

function lroResponse(): Record<string, Response> {
  return {
    "200": {
      description: "Long-running operation response",
      content: {
        "application/json": {
          schema: { $ref: AEP_OPERATION_REF },
        },
      },
    },
  };
}

export function convertToOpenAPI(api: API): OpenAPI {
  const paths: Record<string, PathItem> = {};
  const components = {
    schemas: {} as Record<string, Schema>,
  };

  for (const r of Object.values(api.resources)) {
    const schema = { ...r.schema };
    const bindings = generateResourcePatternBindings(r);

    const patterns: string[] = [];
    const schemaRef = `#/components/schemas/${r.singular}`;
    const resourceSchema: Schema = { $ref: schemaRef };
    const singular = r.singular;

    const bodyParam: RequestBody = {
      required: true,
      content: {
        "application/json": {
          schema: resourceSchema,
        },
      },
    };

    const resourceResponse: Response = {
      description: "Successful response",
      content: {
        "application/json": {
          schema: resourceSchema,
        },
      },
    };

    const ifMatchParam: Parameter = {
      in: "header",
      name: HEADER_IF_MATCH_NAME,
      required: false,
      schema: { type: "string" },
    };

    for (const binding of bindings) {
      const { parentPattern, collection, idParamName } = binding;
      const pwp = { pattern: parentPattern, params: binding.params };
      const idParam: Parameter = {
        in: "path",
        name: idParamName,
        required: true,
        schema: { type: "string" },
      };
      const resourcePath = `${pwp.pattern}${collection}/{${idParamName}}`;
      patterns.push(resourcePath.slice(1));

      if (r.listMethod) {
        const listPath = `${pwp.pattern}${collection}`;
        const responseProperties: Record<string, Schema> = {
          results: {
            type: "array",
            items: resourceSchema,
          },
          nextPageToken: {
            type: "string",
          },
        };

        if (r.listMethod.hasUnreachableResources) {
          responseProperties.unreachable = {
            type: "array",
            items: { type: "string" },
          };
        }

        const params: Parameter[] = [
          ...pwp.params,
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
        ];

        if (r.listMethod.supportsSkip) {
          params.push({
            in: "query",
            name: "skip",
            required: false,
            schema: { type: "integer" },
          });
        }

        if (r.listMethod.supportsFilter) {
          params.push({
            in: "query",
            name: "filter",
            required: false,
            schema: { type: "string" },
          });
        }

        if (r.listMethod.supportsOrderBy) {
          params.push({
            in: "query",
            name: FIELD_ORDER_BY_NAME,
            required: false,
            schema: { type: "string" },
          });
        }

        addMethodToPath(paths, listPath, "get", {
          operationId: `List${kebabToPascalCase(singular)}`,
          description: `List method for ${singular}`,
          parameters: params,
          responses: {
            "200": {
              description: "Successful response",
              content: {
                "application/json": {
                  schema: {
                    type: "object",
                    properties: responseProperties,
                  },
                },
              },
            },
          },
        });
      }

      if (r.createMethod) {
        const createPath = `${pwp.pattern}${collection}`;
        const params: Parameter[] = [...pwp.params];
        if (r.createMethod.supportsUserSettableCreate) {
          params.push({
            in: "query",
            name: "id",
            required: false,
            schema: { type: "string" },
          });
        }
        if (r.createMethod.supportsRequestID) {
          params.push({
            in: "query",
            name: FIELD_REQUEST_ID_NAME,
            required: false,
            schema: { type: "string" },
          });
        }

        const methodInfo: Operation = {
          operationId: `Create${kebabToPascalCase(singular)}`,
          description: `Create method for ${singular}`,
          parameters: params,
          requestBody: bodyParam,
          responses: {
            "200": resourceResponse,
          },
        };
        if (r.createMethod.isLongRunning) {
          methodInfo["x-aep-long-running-operation"] = {
            response: { schema: resourceSchema },
          };
          methodInfo.responses = lroResponse();
        }

        addMethodToPath(paths, createPath, "post", methodInfo);
      }

      if (r.getMethod) {
        addMethodToPath(paths, resourcePath, "get", {
          operationId: `Get${kebabToPascalCase(singular)}`,
          description: `Get method for ${singular}`,
          parameters: [...pwp.params, idParam],
          responses: {
            "200": resourceResponse,
          },
        });
      }

      if (r.updateMethod) {
        const params: Parameter[] = [...pwp.params, idParam];
        if (r.updateMethod.supportsIfMatch) {
          params.push(ifMatchParam);
        }
        const methodInfo: Operation = {
          operationId: `Update${kebabToPascalCase(singular)}`,
          description: `Update method for ${singular}`,
          parameters: params,
          requestBody: {
            required: true,
            content: {
              "application/merge-patch+json": {
                schema: resourceSchema,
              },
            },
          },
          responses: {
            "200": {
              description: "Successful response",
              content: {
                "application/merge-patch+json": {
                  schema: resourceSchema,
                },
              },
            },
          },
        };
        if (r.updateMethod.isLongRunning) {
          methodInfo["x-aep-long-running-operation"] = {
            response: { schema: resourceSchema },
          };
          methodInfo.responses = lroResponse();
        }
        addMethodToPath(paths, resourcePath, "patch", methodInfo);
      }

      if (r.applyMethod) {
        const params: Parameter[] = [...pwp.params, idParam];
        if (r.applyMethod.supportsIfMatch) {
          params.push(ifMatchParam);
        }
        const methodInfo: Operation = {
          operationId: `Apply${kebabToPascalCase(singular)}`,
          description: `Apply method for ${singular}`,
          parameters: params,
          requestBody: bodyParam,
          responses: {
            "200": resourceResponse,
            "201": resourceResponse,
          },
        };
        if (r.applyMethod.isLongRunning) {
          methodInfo["x-aep-long-running-operation"] = {
            response: { schema: resourceSchema },
          };
          methodInfo.responses = lroResponse();
        }
        addMethodToPath(paths, resourcePath, "put", methodInfo);
      }

      if (r.deleteMethod) {
        const params: Parameter[] = [...pwp.params, idParam];
        if (r.children.length > 0 || r.deleteMethod.supportsForce) {
          params.push({
            in: "query",
            name: FIELD_FORCE_NAME,
            required: false,
            schema: { type: "boolean" },
          });
        }
        if (r.deleteMethod.supportsIfMatch) {
          params.push(ifMatchParam);
        }

        const methodInfo: Operation = {
          operationId: `Delete${kebabToPascalCase(singular)}`,
          description: `Delete method for ${singular}`,
          parameters: params,
          responses: {
            "204": {
              description: "Successful response",
              content: {
                "application/json": {
                  schema: {},
                },
              },
            },
          },
        };
        if (r.deleteMethod.isLongRunning) {
          methodInfo["x-aep-long-running-operation"] = {
            response: { schema: {} },
          };
          methodInfo.responses = lroResponse();
        }

        addMethodToPath(paths, resourcePath, "delete", methodInfo);
      }

      for (const custom of r.customMethods) {
        const methodType = custom.method.toLowerCase();
        const cmPath = custom.isCollectionMethod
          ? `${pwp.pattern}${collection}:${custom.name}`
          : `${resourcePath}:${custom.name}`;
        const cmParams: Parameter[] = custom.isCollectionMethod
          ? [...pwp.params]
          : [...pwp.params, idParam];
        const methodInfo: Operation = {
          operationId: `:${kebabToPascalCase(custom.name)}${kebabToPascalCase(singular)}`,
          description: `Custom method ${custom.name} for ${singular}`,
          parameters: cmParams,
          responses: {
            "200": {
              description: "Successful response",
              content: {
                "application/json": {
                  schema: custom.response || undefined,
                },
              },
            },
          },
        };

        if (custom.method === "POST") {
          methodInfo.requestBody = {
            required: true,
            content: {
              "application/json": {
                schema: custom.request || undefined,
              },
            },
          };
        }

        if (custom.isLongRunning) {
          methodInfo["x-aep-long-running-operation"] = {
            response: { schema: custom.response || { type: "object" } },
          };
          methodInfo.responses = lroResponse();
        }

        addMethodToPath(paths, cmPath, methodType, methodInfo);
      }
    }

    const parents = r.parents.map((p) => p.singular);
    schema["x-aep-resource"] = {
      singular: r.singular,
      plural: r.plural,
      patterns,
      parents,
      ...(schema["x-aep-resource"]?.type
        ? { type: schema["x-aep-resource"].type }
        : {}),
    };

    components.schemas[r.singular] = schema;
  }

  for (const [k, v] of Object.entries(api.schemas)) {
    components.schemas[k] = v;
  }

  const contact = api.contact
    ? {
        name: api.contact.name,
        email: api.contact.email,
        url: api.contact.url,
      }
    : undefined;

  return {
    openapi: "3.1.0",
    servers: [{ url: api.serverURL }],
    info: {
      title: api.name,
      version: "version not set",
      description: `An API for ${api.name}`,
      contact,
    },
    paths,
    components,
  };
}

interface ResourcePatternBinding {
  parentPattern: string;
  collection: string;
  idParamName: string;
  params: PathWithParams["params"];
}

function generateResourcePatternBindings(
  resource: Resource,
): ResourcePatternBinding[] {
  const patternList = allPatternElems(resource);
  if (patternList.length > 0) {
    return patternList.map((elems) => {
      const collection = `/${elems[elems.length - 2]}`;
      const idParamName = elems[elems.length - 1].replace(/^\{|\}$/g, "");
      const params: PathWithParams["params"] = [];
      for (let i = 0; i < elems.length - 2; i += 2) {
        const pElem = elems[i + 1];
        params.push({
          in: "path",
          name: pElem.slice(1, -1),
          required: true,
          schema: { type: "string" },
        });
      }
      const prefix = elems.slice(0, elems.length - 2).join("/");
      return {
        parentPattern: prefix ? `/${prefix}` : "",
        collection,
        idParamName,
        params,
      };
    });
  }

  const [collection, parentPWPS] = generateParentPatternsWithParams(resource);
  const effectivePWPS =
    parentPWPS.length > 0 ? parentPWPS : [{ pattern: "", params: [] }];
  return effectivePWPS.map((pwp) => ({
    parentPattern: pwp.pattern,
    collection,
    idParamName: resource.singular,
    params: pwp.params,
  }));
}

export function generateParentPatternsWithParams(
  resource: Resource,
): [string, PathWithParams[]] {
  const patternList = allPatternElems(resource);
  if (patternList.length > 0) {
    const first = patternList[0];
    const collection = `/${first[first.length - 2]}`;
    const pwps: PathWithParams[] = [];

    for (const elems of patternList) {
      const params: PathWithParams["params"] = [];
      for (let i = 0; i < elems.length - 2; i += 2) {
        const pElem = elems[i + 1];
        params.push({
          in: "path",
          name: pElem.slice(1, -1),
          required: true,
          schema: { type: "string" },
        });
      }

      const pattern = elems.slice(0, elems.length - 2).join("/");
      pwps.push({
        pattern: pattern ? `/${pattern}` : "",
        params,
      });
    }

    return [collection, pwps];
  }

  const collection = `/${collectionName(resource)}`;
  const pwps: PathWithParams[] = [];

  for (const parent of resource.parents) {
    const singular = parent.singular;
    const basePattern = `/${collectionName(parent)}/{${singular}}`;
    const baseParam = {
      in: "path",
      name: singular,
      required: true,
      schema: { type: "string" },
      "x-aep-resource-reference": { resource: singular },
    };

    if (parent.parents.length === 0) {
      pwps.push({
        pattern: basePattern,
        params: [baseParam],
      });
    } else {
      const [, parentPWPS] = generateParentPatternsWithParams(parent);
      for (const parentPWP of parentPWPS) {
        const params = [...parentPWP.params, baseParam];
        const pattern = `${parentPWP.pattern}${basePattern}`;
        pwps.push({ pattern, params });
      }
    }
  }

  return [collection, pwps];
}

function addMethodToPath(
  paths: Record<string, PathItem>,
  path: string,
  method: string,
  methodInfo: PathItem[keyof PathItem],
): void {
  let methods = paths[path];
  if (!methods) {
    methods = {};
    paths[path] = methods;
  }

  switch (method) {
    case "get":
      methods.get = methodInfo;
      break;
    case "post":
      methods.post = methodInfo;
      break;
    case "patch":
      methods.patch = methodInfo;
      break;
    case "put":
      methods.put = methodInfo;
      break;
    case "delete":
      methods.delete = methodInfo;
      break;
  }
}

export function parseOpenAPI(openapi: OpenAPI): OpenAPI {
  return openapi;
}

export function getPathItem(
  openapi: OpenAPI,
  path: string,
): PathItem | undefined {
  return openapi.paths[path];
}

export function getSchema(schema: Schema | undefined): Schema {
  if (!schema) {
    return { type: "object", properties: {} };
  }
  if ("$ref" in schema && schema.$ref) {
    const refSchema: Schema = {
      type: "object",
      properties: {},
      $ref: schema.$ref,
    };
    return refSchema;
  }
  return {
    ...schema,
    type: schema.type || "object",
  };
}

export function getMethod(
  openapi: OpenAPI,
  path: string,
  method: string,
): PathItem[keyof PathItem] | undefined {
  const pathItem = getPathItem(openapi, path);
  if (!pathItem) {
    return undefined;
  }
  return pathItem[method as keyof PathItem];
}

export function getParameters(
  openapi: OpenAPI,
  path: string,
  method: string,
): Parameter[] | undefined {
  const methodItem = getMethod(openapi, path, method);
  if (!methodItem || !("parameters" in methodItem)) {
    return undefined;
  }
  return methodItem.parameters;
}

export function getRequestBody(
  methodInfo: PathItem[keyof PathItem],
): RequestBody | undefined {
  if (!methodInfo || !("requestBody" in methodInfo)) {
    return undefined;
  }
  const requestBody = (methodInfo as { requestBody?: RequestBody }).requestBody;
  return requestBody;
}

export function getResponses(
  openapi: OpenAPI,
  path: string,
  method: string,
): Record<string, Response> | undefined {
  const methodItem = getMethod(openapi, path, method);
  if (!methodItem || !("responses" in methodItem)) {
    return undefined;
  }
  return methodItem.responses;
}
