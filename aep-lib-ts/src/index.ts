// Main exports for the aep-lib-ts package
export * from "./cases/cases.js";
export * from "./api/api.js";
export * from "./api/resource.js";
export * from "./api/operation.js";
export * from "./api/loader.js";
export * from "./api/openapi.js";
export * from "./openapi/openapi.js";
export * from "./client/client.js";
export * from "./constants/constants.js";
export { logger } from "./utils/logger.js";

// Re-export types with explicit naming to avoid conflicts
export type {
  API,
  ApplyMethod,
  CustomMethod,
  CreateMethod,
  DeleteMethod,
  GetMethod,
  ListMethod,
  UpdateMethod,
  Resource,
  PatternInfo,
  PathWithParams,
} from "./api/types.js";

export type {
  Components,
  Contact,
  Discriminator,
  Info,
  MediaType,
  OAuthFlow,
  OAuthFlows,
  OpenAPI,
  Operation,
  Parameter,
  PathItem,
  RequestBody,
  Response,
  Schema,
  SecurityRequirement,
  SecurityScheme,
  Server,
  ServerVariable,
  XAEPField,
  XAEPLongRunningOperation,
  XAEPLongRunningOperationMetadata,
  XAEPLongRunningOperationResponse,
  XAEPResource,
  XAEPResourceRef,
} from "./openapi/types.js";

export {
  APPLICATION_JSON,
  ContentType,
  JSON_MERGE_PATCH,
  OAS2,
  OAS3,
} from "./openapi/types.js";
