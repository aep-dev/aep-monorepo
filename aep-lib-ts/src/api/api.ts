import { API, PatternInfo, Resource, CustomMethod } from "./types.js";
import {
  APPLICATION_JSON,
  Contact,
  JSON_MERGE_PATCH,
  OpenAPI,
  Parameter,
  PathItem,
  Schema,
  Response as OpenAPIResponse,
  RequestBody as OpenAPIRequestBody,
} from "../openapi/types.js";
import { normalizeSchema } from "../openapi/openapi.js";
import {
  FIELD_ETAG_NAME,
  FIELD_FILTER_NAME,
  FIELD_FORCE_NAME,
  FIELD_ID_NAME,
  FIELD_NEXT_PAGE_TOKEN_NAME,
  FIELD_ORDER_BY_NAME,
  FIELD_REQUEST_ID_NAME,
  FIELD_RESULTS_NAME,
  FIELD_SKIP_NAME,
  FIELD_UNREACHABLE_NAME,
  HEADER_IF_MATCH_NAME,
} from "../constants/constants.js";
import { addPattern, allPatternElems, getPatterns } from "./resource.js";
import { pascalCaseToKebabCase } from "../cases/cases.js";
import { logger } from "../utils/logger.js";

export class APIClient {
  private api: API;

  constructor(api: API) {
    this.api = api;
  }

  static async fromOpenAPI(
    openAPI: OpenAPI,
    serverURL: string = "",
    pathPrefix: string = "",
  ): Promise<APIClient> {
    if (!openAPI.openapi && !openAPI.swagger) {
      throw new Error(
        "Unable to detect OAS version. Please add an openapi or swagger field",
      );
    }
    logger.info(`reading openapi file: ${openAPI.openapi || openAPI.swagger}`);
    const resourceBySingular: Record<string, Resource> = {};
    const customMethodsByPattern: Record<string, CustomMethod[]> = {};
    const collectionCustomMethodsByPattern: Record<string, CustomMethod[]> = {};

    // Parse paths to find possible resources
    for (const [path, pathItem] of Object.entries(openAPI.paths)) {
      const trimmedPath = path.slice(pathPrefix.length);
      const patternInfo = getPatternInfo(trimmedPath);

      if (!patternInfo) {
        continue;
      }

      let schemaRef: Schema | null = null;
      const r: Partial<Resource> = {};

      if (patternInfo.customMethodName) {
        const pattern = trimmedPath.split(":")[0].slice(1);
        const isCollection = !patternInfo.isResourcePattern;
        const parsed = await parseCustomMethods(
          openAPI,
          pathItem,
          patternInfo.customMethodName,
          isCollection,
        );
        if (isCollection) {
          if (!collectionCustomMethodsByPattern[pattern]) {
            collectionCustomMethodsByPattern[pattern] = [];
          }
          collectionCustomMethodsByPattern[pattern].push(...parsed);
        } else {
          if (!customMethodsByPattern[pattern]) {
            customMethodsByPattern[pattern] = [];
          }
          customMethodsByPattern[pattern].push(...parsed);
        }
      } else if (patternInfo.isResourcePattern) {
        if (pathItem.delete) {
          const opLRO = pathItem.delete["x-aep-long-running-operation"];
          r.deleteMethod = {
            isLongRunning: opLRO != null,
            supportsForce: hasParam(
              pathItem.delete.parameters,
              FIELD_FORCE_NAME,
              "",
            ),
            supportsIfMatch: hasHeaderParam(
              pathItem.delete.parameters,
              HEADER_IF_MATCH_NAME,
            ),
          };
          if (opLRO?.response?.schema) {
            schemaRef = opLRO.response.schema;
          }
        }
        if (pathItem.get) {
          const response = pathItem.get.responses?.["200"];
          if (response) {
            schemaRef = getJSONSchemaFromResponse(response, openAPI);
            r.getMethod = {};
          }
        }
        if (pathItem.patch) {
          const opLRO = pathItem.patch["x-aep-long-running-operation"];
          const response = pathItem.patch.responses?.["200"];
          if (response) {
            if (opLRO?.response?.schema) {
              schemaRef = opLRO.response.schema;
            } else {
              schemaRef = getJSONSchemaFromResponse(response, openAPI);
            }
            r.updateMethod = {
              isLongRunning: opLRO != null,
              supportsIfMatch: hasHeaderParam(
                pathItem.patch.parameters,
                HEADER_IF_MATCH_NAME,
              ),
            };
          }
        }
        if (pathItem.put) {
          const opLRO = pathItem.put["x-aep-long-running-operation"];
          const response =
            pathItem.put.responses?.["200"] || pathItem.put.responses?.["201"];
          if (response) {
            if (opLRO?.response?.schema) {
              schemaRef = opLRO.response.schema;
            } else {
              schemaRef = getJSONSchemaFromResponse(response, openAPI);
            }
            r.applyMethod = {
              isLongRunning: opLRO != null,
              supportsIfMatch: hasHeaderParam(
                pathItem.put.parameters,
                HEADER_IF_MATCH_NAME,
              ),
            };
          }
        }
      } else {
        if (pathItem.post) {
          const response =
            pathItem.post.responses?.["200"] ||
            pathItem.post.responses?.["201"];
          if (response) {
            const opLRO = pathItem.post["x-aep-long-running-operation"];
            if (opLRO?.response?.schema) {
              schemaRef = opLRO.response.schema;
            } else {
              schemaRef = getJSONSchemaFromResponse(response, openAPI);
            }
            r.createMethod = {
              supportsUserSettableCreate: hasParam(
                pathItem.post.parameters,
                FIELD_ID_NAME,
                "",
              ),
              supportsRequestID: hasParam(
                pathItem.post.parameters,
                FIELD_REQUEST_ID_NAME,
                "",
              ),
              isLongRunning: opLRO != null,
            };
          }
        }

        if (pathItem.get) {
          const response = pathItem.get.responses?.["200"];
          if (response) {
            const respSchema = getJSONSchemaFromResponse(response, openAPI);
            if (!respSchema) {
              logger.warn(
                `Resource ${path} has a LIST method with a response schema, but the response schema is null.`,
              );
            } else {
              const resolvedSchema = await dereferenceSchema(
                respSchema,
                openAPI,
              );
              const [itemsField, itemSchema] =
                findListItemsProperty(resolvedSchema);

              if (itemSchema) {
                schemaRef = itemSchema;
                const listMethod: NonNullable<Resource["listMethod"]> = {
                  hasUnreachableResources: false,
                  supportsFilter: false,
                  supportsSkip: false,
                  supportsOrderBy: false,
                  itemsField,
                };

                if (resolvedSchema.properties?.[FIELD_NEXT_PAGE_TOKEN_NAME]) {
                  listMethod.nextPageTokenField = FIELD_NEXT_PAGE_TOKEN_NAME;
                } else if (resolvedSchema.properties?.["nextPageToken"]) {
                  listMethod.nextPageTokenField = "nextPageToken";
                }

                if (resolvedSchema.properties?.[FIELD_UNREACHABLE_NAME]) {
                  listMethod.hasUnreachableResources = true;
                }

                for (const param of pathItem.get.parameters || []) {
                  switch (param.name) {
                    case FIELD_SKIP_NAME:
                      listMethod.supportsSkip = true;
                      break;
                    case FIELD_UNREACHABLE_NAME:
                      listMethod.hasUnreachableResources = true;
                      break;
                    case FIELD_FILTER_NAME:
                      listMethod.supportsFilter = true;
                      break;
                    case FIELD_ORDER_BY_NAME:
                      listMethod.supportsOrderBy = true;
                      break;
                  }
                }
                r.listMethod = listMethod;
              } else {
                logger.warn(
                  `Resource ${path} has a LIST method with a response schema, but the items field is not present or is not an array.`,
                );
              }
            }
          }
        }
      }

      if (schemaRef && !patternInfo.customMethodName) {
        const parts = schemaRef.$ref?.split("/") || [];
        const key = parts[parts.length - 1];
        const singular = pascalCaseToKebabCase(key);
        const pattern = trimmedPath.split("/").slice(1);

        if (!patternInfo.isResourcePattern) {
          let finalSingular = singular;
          if (pattern.length >= 3) {
            const parent = pattern[pattern.length - 3].slice(1, -1); // Remove curly braces
            if (singular.startsWith(parent)) {
              finalSingular = singular.slice(parent.length + 1);
            }
          }
          pattern.push(`{${finalSingular}}`);
        }

        const dereferencedSchema = await dereferenceSchema(schemaRef, openAPI);

        const resource = await getOrPopulateResource(
          singular,
          pattern,
          dereferencedSchema,
          resourceBySingular,
          openAPI,
        );

        foldResourceMethods(r, resource);
      }
    }

    // Map resource-level custom methods to resources across all patterns
    for (const [pattern, customMethods] of Object.entries(
      customMethodsByPattern,
    )) {
      const resource = Object.values(resourceBySingular).find((r) =>
        resourceHasPattern(r, pattern),
      );
      if (resource) {
        resource.customMethods.push(...customMethods);
      }
    }

    // Map collection-level custom methods to resources across all collection patterns
    for (const [pattern, customMethods] of Object.entries(
      collectionCustomMethodsByPattern,
    )) {
      const resource = Object.values(resourceBySingular).find((r) =>
        resourceHasCollectionPattern(r, pattern),
      );
      if (resource) {
        resource.customMethods.push(...customMethods);
      }
    }

    if (!serverURL) {
      if (openAPI.servers && openAPI.servers.length > 0) {
        serverURL = openAPI.servers[0].url + pathPrefix;
      }
    }

    if (!serverURL || serverURL === "undefined") {
      throw new Error("No server URL found in openapi, and none was provided");
    }

    // Add non-resource schemas to API's schemas
    const schemas: Record<string, Schema> = {};
    for (const [key, schema] of Object.entries(
      openAPI.components?.schemas || {},
    )) {
      if (!resourceBySingular[key]) {
        schemas[key] = normalizeSchema(schema);
      }
    }

    return new APIClient({
      serverURL,
      name: openAPI.info.title,
      contact: getContact(openAPI.info.contact),
      resources: resourceBySingular,
      schemas,
    });
  }

  resources(): Record<string, Resource> {
    return this.api.resources;
  }

  getResource(resource: string): Resource {
    const r = this.api.resources[resource];
    if (!r) {
      throw new Error(`Resource "${resource}" not found`);
    }
    return r;
  }

  serverUrl(): string {
    return this.api.serverURL;
  }
}

async function parseCustomMethods(
  openAPI: OpenAPI,
  pathItem: PathItem,
  customMethodName: string,
  isCollection: boolean,
): Promise<CustomMethod[]> {
  const result: CustomMethod[] = [];

  if (pathItem.post) {
    const response =
      pathItem.post.responses?.["200"] || pathItem.post.responses?.["201"];
    if (response) {
      const lroDetails = pathItem.post["x-aep-long-running-operation"];
      let schema = getJSONSchemaFromResponse(response, openAPI);
      if (lroDetails?.response?.schema) {
        schema = lroDetails.response.schema;
      }
      const responseSchema = schema
        ? await dereferenceSchema(schema, openAPI)
        : null;

      let requestSchema: Schema | null = null;
      if (pathItem.post.requestBody) {
        const reqSchema = getSchemaFromRequestBody(
          pathItem.post.requestBody,
          openAPI,
        );
        requestSchema = reqSchema
          ? await dereferenceSchema(reqSchema, openAPI)
          : null;
      }

      result.push({
        name: customMethodName,
        method: "POST",
        request: requestSchema,
        response: responseSchema,
        isLongRunning: lroDetails != null,
        isCollectionMethod: isCollection,
      });
    }
  }

  if (pathItem.get) {
    const response = pathItem.get.responses?.["200"];
    if (response) {
      const lroDetails = pathItem.get["x-aep-long-running-operation"];
      let schema = getJSONSchemaFromResponse(response, openAPI);
      if (lroDetails?.response?.schema) {
        schema = lroDetails.response.schema;
      }
      const responseSchema = schema
        ? await dereferenceSchema(schema, openAPI)
        : null;

      result.push({
        name: customMethodName,
        method: "GET",
        request: null,
        response: responseSchema,
        isLongRunning: lroDetails != null,
        isCollectionMethod: isCollection,
      });
    }
  }

  return result;
}

function hasParam(
  params: Parameter[] | undefined,
  name: string,
  location: string,
): boolean {
  if (!params) {
    return false;
  }
  for (const param of params) {
    if (param.name !== name) {
      continue;
    }
    if (location && param.in !== location) {
      continue;
    }
    return true;
  }
  return false;
}

function hasHeaderParam(
  params: Parameter[] | undefined,
  name: string,
): boolean {
  if (!params) {
    return false;
  }
  const lower = name.toLowerCase();
  for (const param of params) {
    if (
      param.name?.toLowerCase() === lower &&
      (!param.in || param.in.toLowerCase() === "header")
    ) {
      return true;
    }
  }
  return false;
}

/**
 * Deterministically selects the resource array property from a List response
 * schema, preferring `results` and ignoring `unreachable`.
 */
function findListItemsProperty(
  resolvedSchema: Schema,
): [string, Schema | null] {
  const properties = resolvedSchema.properties;
  if (!properties) {
    return ["", null];
  }
  const resultsProp = properties[FIELD_RESULTS_NAME];
  if (resultsProp && resultsProp.type === "array" && resultsProp.items) {
    return [FIELD_RESULTS_NAME, resultsProp.items];
  }
  const keys = Object.keys(properties).sort();
  for (const k of keys) {
    if (k === FIELD_UNREACHABLE_NAME) {
      continue;
    }
    const prop = properties[k];
    if (prop.type === "array" && prop.items) {
      return [k, prop.items];
    }
  }
  return ["", null];
}

function resourceHasPattern(r: Resource, pattern: string): boolean {
  return getPatterns(r).includes(pattern);
}

function resourceHasCollectionPattern(
  r: Resource,
  collectionPattern: string,
): boolean {
  for (const elems of allPatternElems(r)) {
    if (
      elems.length >= 2 &&
      elems.slice(0, elems.length - 1).join("/") === collectionPattern
    ) {
      return true;
    }
  }
  return false;
}

function getPatternInfo(path: string): PatternInfo | null {
  let customMethodName = "";
  if (path.includes(":")) {
    const parts = path.split(":");
    path = parts[0];
    customMethodName = parts[1];
  }

  const pattern = path.split("/").slice(1);
  for (let i = 0; i < pattern.length; i++) {
    const segment = pattern[i];
    const wrapped = segment.startsWith("{") && segment.endsWith("}");
    const wantWrapped = i % 2 === 1;
    if (wrapped !== wantWrapped) {
      return null;
    }
  }

  return {
    isResourcePattern: pattern.length % 2 === 0,
    customMethodName,
  };
}

async function getOrPopulateResource(
  singular: string,
  pattern: string[],
  schema: Schema,
  resourceBySingular: Record<string, Resource>,
  openAPI: OpenAPI,
): Promise<Resource> {
  if (resourceBySingular[singular]) {
    addPattern(resourceBySingular[singular], pattern);
    return resourceBySingular[singular];
  }

  const normalizedSchema = normalizeSchema(schema);
  const hasETag = Boolean(normalizedSchema.properties?.[FIELD_ETAG_NAME]);

  let resource: Resource;

  if (normalizedSchema["x-aep-resource"]) {
    const xaep = normalizedSchema["x-aep-resource"];
    resource = {
      singular: xaep.singular || singular,
      plural: xaep.plural || plural(singular),
      parents: [],
      children: [],
      patternElems: [],
      patterns: [],
      hasETag,
      schema: normalizedSchema,
      customMethods: [],
    };
    for (const rawPattern of xaep.patterns || []) {
      const elems = rawPattern.replace(/^\//, "").split("/").filter(Boolean);
      if (elems.length > 0) {
        addPattern(resource, elems);
      }
    }
    if (!resource.patterns || resource.patterns.length === 0) {
      addPattern(resource, pattern);
    }
  } else {
    resource = {
      singular,
      plural: plural(singular),
      parents: [],
      children: [],
      patternElems: [],
      patterns: [],
      hasETag,
      schema: normalizedSchema,
      customMethods: [],
    };
    addPattern(resource, pattern);
  }

  if (normalizedSchema["x-aep-resource"]?.parents) {
    for (const parentSingular of normalizedSchema["x-aep-resource"].parents) {
      const parentSchema =
        openAPI.swagger === "2.0"
          ? openAPI.definitions?.[parentSingular]
          : openAPI.components?.schemas[parentSingular];
      if (!parentSchema) {
        throw new Error(
          `Resource "${singular}" parent "${parentSingular}" not found`,
        );
      }

      const parentResource = await getOrPopulateResource(
        parentSingular,
        [],
        parentSchema,
        resourceBySingular,
        openAPI,
      );

      resource.parents.push(parentResource);
      parentResource.children.push(resource);
    }
  }

  resourceBySingular[singular] = resource;
  return resource;
}

function foldResourceMethods(from: Partial<Resource>, into: Resource): void {
  if (from.getMethod) into.getMethod = from.getMethod;
  if (from.listMethod) into.listMethod = from.listMethod;
  if (from.applyMethod) into.applyMethod = from.applyMethod;
  if (from.createMethod) into.createMethod = from.createMethod;
  if (from.updateMethod) into.updateMethod = from.updateMethod;
  if (from.deleteMethod) into.deleteMethod = from.deleteMethod;
}

function getContact(contact?: Contact): Contact | null {
  if (!contact || (!contact.name && !contact.email && !contact.url)) {
    return null;
  }
  return contact;
}

function getJSONSchemaFromResponse(
  response: OpenAPIResponse,
  openAPI: OpenAPI,
): Schema | null {
  if (openAPI.swagger === "2.0") {
    return response.schema || null;
  }
  return (
    response.content?.[APPLICATION_JSON]?.schema ||
    response.content?.[JSON_MERGE_PATCH]?.schema ||
    null
  );
}

function getSchemaFromRequestBody(
  requestBody: OpenAPIRequestBody,
  openAPI: OpenAPI,
): Schema | null {
  if (openAPI.swagger === "2.0") {
    return requestBody.schema || null;
  }
  return (
    requestBody.content?.[APPLICATION_JSON]?.schema ||
    requestBody.content?.[JSON_MERGE_PATCH]?.schema ||
    null
  );
}

async function dereferenceSchema(
  schema: Schema,
  openAPI: OpenAPI,
): Promise<Schema> {
  if (!schema.$ref) {
    return normalizeSchema(schema);
  }

  if (schema.$ref.startsWith("http://") || schema.$ref.startsWith("https://")) {
    logger.debug(`Fetching external schema from ${schema.$ref}...`);
    const response = await fetch(schema.$ref);
    if (!response.ok) {
      throw new Error(`Failed to fetch external schema: ${schema.$ref}`);
    }
    const externalSchema = (await response.json()) as Schema;
    logger.debug(
      `Final schema fetched from ${schema.$ref}: ${JSON.stringify(externalSchema)}`,
    );
    return dereferenceSchema(externalSchema, openAPI);
  }

  const parts = schema.$ref.split("/");
  const key = parts[parts.length - 1];
  let childSchema: Schema | undefined;

  if (openAPI.swagger === "2.0") {
    childSchema = openAPI.definitions?.[key];
  } else {
    childSchema = openAPI.components?.schemas[key];
  }

  if (!childSchema) {
    throw new Error(`Schema "${schema.$ref}" not found`);
  }

  return dereferenceSchema(childSchema, openAPI);
}

function plural(singular: string): string {
  return singular + "s";
}
