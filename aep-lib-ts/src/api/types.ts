import type { Contact, Schema, XAEPResourceRef } from "../openapi/types.js";

export interface API {
  serverURL: string;
  name: string;
  contact: Contact | null;
  schemas: Record<string, Schema>;
  resources: Record<string, Resource>;
}

export interface Resource {
  singular: string;
  plural: string;
  parents: Resource[];
  children: Resource[];
  patternElems: string[];
  patterns?: string[][];
  /** Reports whether the resource schema defines an etag property (AEP-154). */
  hasETag?: boolean;
  schema: Schema;
  getMethod?: GetMethod;
  listMethod?: ListMethod;
  applyMethod?: ApplyMethod;
  createMethod?: CreateMethod;
  updateMethod?: UpdateMethod;
  deleteMethod?: DeleteMethod;
  customMethods: CustomMethod[];
}

export type GetMethod = object;

export interface ListMethod {
  hasUnreachableResources: boolean;
  supportsFilter: boolean;
  supportsSkip: boolean;
  supportsOrderBy?: boolean;
  itemsField?: string;
  nextPageTokenField?: string;
}

export interface CreateMethod {
  supportsUserSettableCreate: boolean;
  supportsRequestID?: boolean;
  isLongRunning?: boolean;
}

export interface ApplyMethod {
  isLongRunning?: boolean;
  supportsIfMatch?: boolean;
}

export interface UpdateMethod {
  isLongRunning?: boolean;
  supportsIfMatch?: boolean;
}

export interface DeleteMethod {
  isLongRunning?: boolean;
  supportsForce?: boolean;
  supportsIfMatch?: boolean;
}

export interface CustomMethod {
  name: string;
  method: string;
  request: Schema | null;
  response: Schema | null;
  isLongRunning?: boolean;
  isCollectionMethod?: boolean;
}

export interface PatternInfo {
  isResourcePattern: boolean;
  customMethodName: string;
}

export interface PathWithParams {
  pattern: string;
  params: Array<{
    in: string;
    name: string;
    required: boolean;
    schema: Schema;
    "x-aep-resource-reference"?: XAEPResourceRef;
  }>;
}
