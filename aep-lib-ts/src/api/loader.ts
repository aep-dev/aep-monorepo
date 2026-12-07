import { FIELD_PATH_NAME, FIELD_PATH_NUMBER } from "../constants/constants.js";
import type { API, Resource } from "./types.js";

const singularPluralRegex = /^[a-z][a-z0-9_-]*[a-z0-9]$/;

interface RawJSONResource extends Omit<Resource, "parents" | "children"> {
  parents?: Array<string | Resource>;
  children?: Resource[];
}

interface RawJSONAPI extends Omit<API, "resources"> {
  resources: Record<string, RawJSONResource>;
}

/**
 * Loads an AEP API definition from JSON and populates implicit fields (such as
 * the read-only `path` property) while validating resource names and parent references.
 */
export function loadAPIFromJson(data: string): API {
  let raw: RawJSONAPI;
  try {
    raw = JSON.parse(data) as RawJSONAPI;
  } catch (error) {
    throw new Error(
      `error unmarshalling API: ${error instanceof Error ? error.message : String(error)}`,
    );
  }

  const resources: Record<string, Resource> = {};
  const parentNamesByResource: Record<string, string[]> = {};

  for (const [name, rawRes] of Object.entries(raw.resources || {})) {
    const parentNames: string[] = [];
    const parentObjs: Resource[] = [];
    for (const p of rawRes.parents || []) {
      if (typeof p === "string") {
        parentNames.push(p);
      } else {
        parentObjs.push(p);
      }
    }
    parentNamesByResource[name] = parentNames;
    resources[name] = {
      ...rawRes,
      parents: parentObjs,
      children: rawRes.children || [],
      patternElems: rawRes.patternElems || [],
      customMethods: rawRes.customMethods || [],
      schema: rawRes.schema || { type: "object", properties: {} },
    };
  }

  const api: API = {
    serverURL: raw.serverURL || "",
    name: raw.name || "",
    contact: raw.contact ?? null,
    schemas: raw.schemas || {},
    resources,
  };

  addImplicitFieldsAndValidate(api, parentNamesByResource);
  return api;
}

/**
 * Adds implicit AEP fields (like the read-only `path` property) to every resource
 * in the API, validates singular/plural names, and wires parent-child references.
 */
export function addImplicitFieldsAndValidate(
  api: API,
  parentNamesByResource?: Record<string, string[]>,
): void {
  for (const [name, r] of Object.entries(api.resources)) {
    if (!singularPluralRegex.test(name)) {
      throw new Error(
        `resource name ${name} does not match the regex ${singularPluralRegex.source}`,
      );
    }
    if (!singularPluralRegex.test(r.singular)) {
      throw new Error(
        `singular resource name ${r.singular} does not match the regex ${singularPluralRegex.source}`,
      );
    }
    if (!singularPluralRegex.test(r.plural)) {
      throw new Error(
        `plural resource name ${r.plural} does not match the regex ${singularPluralRegex.source}`,
      );
    }

    if (!r.schema.properties) {
      r.schema.properties = {};
    }
    r.schema.properties[FIELD_PATH_NAME] = {
      type: "string",
      description:
        "The server-assigned path of the resource, which is unique within the service.",
      "x-aep-field": {
        field_number: FIELD_PATH_NUMBER,
      },
      readOnly: true,
    };

    const parentNames = parentNamesByResource?.[name] ?? [];
    for (const pName of parentNames) {
      const parent = api.resources[pName];
      if (!parent) {
        throw new Error(
          `parent resource ${pName} not found for resource ${r.singular}`,
        );
      }
      if (!r.parents.includes(parent)) {
        r.parents.push(parent);
      }
      if (!parent.children.includes(r)) {
        parent.children.push(r);
      }
    }
  }
}
