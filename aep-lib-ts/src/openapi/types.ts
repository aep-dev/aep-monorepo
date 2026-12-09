export const OAS2 = "2.0";
export const OAS3 = "3.0";
export const APPLICATION_JSON = "application/json";
export const JSON_MERGE_PATCH = "application/merge-patch+json";
export const ContentType = APPLICATION_JSON;

export interface Contact {
  name?: string;
  email?: string;
  url?: string;
}

export interface ServerVariable {
  enum?: string[];
  default: string;
  description?: string;
}

export interface Server {
  url: string;
  description?: string;
  variables?: Record<string, ServerVariable>;
}

export interface Info {
  title: string;
  description: string;
  version: string;
  contact?: Contact;
}

export interface XAEPResourceRef {
  resource?: string;
}

export interface XAEPField {
  behavior?: string[];
  resource_reference?: string[];
  resource_reference_child_type?: string[];
  field_number?: number;
}

export interface XAEPLongRunningOperationResponse {
  schema?: Schema;
}

export interface XAEPLongRunningOperationMetadata {
  schema?: Schema;
}

export interface XAEPLongRunningOperation {
  response?: XAEPLongRunningOperationResponse;
  metadata?: XAEPLongRunningOperationMetadata;
}

export interface Parameter {
  $ref?: string;
  name?: string;
  in?: string;
  description?: string;
  required?: boolean;
  deprecated?: boolean;
  schema?: Schema;
  type?: string;
  "x-aep-resource-reference"?: XAEPResourceRef;
  "x-aep-field"?: XAEPField;
}

export interface MediaType {
  schema?: Schema;
}

export interface Response {
  description?: string;
  content?: Record<string, MediaType>;
  schema?: Schema; // OAS 2.0
}

export interface RequestBody {
  description?: string;
  content: Record<string, MediaType>;
  required: boolean;
  schema?: Schema; // OAS 2.0
}

export type SecurityRequirement = Record<string, string[]>;

export interface OAuthFlow {
  authorizationUrl?: string;
  tokenUrl?: string;
  refreshUrl?: string;
  scopes?: Record<string, string>;
}

export interface OAuthFlows {
  implicit?: OAuthFlow;
  password?: OAuthFlow;
  clientCredentials?: OAuthFlow;
  authorizationCode?: OAuthFlow;
}

export interface SecurityScheme {
  type: string;
  description?: string;
  name?: string;
  in?: string;
  scheme?: string;
  bearerFormat?: string;
  flows?: OAuthFlows;
  openIdConnectUrl?: string;
}

export interface Operation {
  summary?: string;
  description?: string;
  operationId?: string;
  tags?: string[];
  deprecated?: boolean;
  parameters?: Parameter[];
  responses?: Record<string, Response>;
  requestBody?: RequestBody;
  security?: SecurityRequirement[];
  "x-aep-long-running-operation"?: XAEPLongRunningOperation;
}

export interface PathItem {
  get?: Operation;
  patch?: Operation;
  post?: Operation;
  put?: Operation;
  delete?: Operation;
}

export interface XAEPResource {
  singular?: string;
  plural?: string;
  patterns?: string[];
  parents?: string[];
  type?: string;
}

export interface Discriminator {
  propertyName: string;
  mapping?: Record<string, string>;
}

export interface Schema {
  type?: string | string[];
  format?: string;
  items?: Schema;
  properties?: Record<string, Schema>;
  $ref?: string;
  "x-aep-resource"?: XAEPResource;
  "x-aep-field"?: XAEPField;
  "x-aep-field-numbers"?: Record<number, string>;
  "x-aep-proto-message-name"?: string;
  readOnly?: boolean;
  writeOnly?: boolean;
  required?: string[];
  description?: string;
  additionalProperties?: boolean | Schema;

  // Composition & polymorphism
  oneOf?: Schema[];
  anyOf?: Schema[];
  allOf?: Schema[];
  discriminator?: Discriminator;

  // Enums, defaults, nullability, and lifecycle
  enum?: unknown[];
  default?: unknown;
  nullable?: boolean;
  deprecated?: boolean;

  // Validation constraints
  minLength?: number;
  maxLength?: number;
  pattern?: string;
  minimum?: number;
  maximum?: number;
  minItems?: number;
  maxItems?: number;
  uniqueItems?: boolean;
}

export interface Components {
  schemas: Record<string, Schema>;
  parameters?: Record<string, Parameter>;
  securitySchemes?: Record<string, SecurityScheme>;
}

export interface OpenAPI {
  swagger?: string; // OAS 2.0
  info: Info;
  openapi?: string; // OAS 3.0+
  servers?: Server[];
  paths: Record<string, PathItem>;
  components?: Components;
  security?: SecurityRequirement[];
  definitions?: Record<string, Schema>; // OAS 2.0
  parameters?: Record<string, Parameter>; // OAS 2.0
}
