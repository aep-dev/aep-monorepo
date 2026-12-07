import type { Resource } from "./types.js";

export function getPattern(resource: Resource): string {
  const elems =
    resource.patternElems.length > 0
      ? resource.patternElems
      : (resource.patterns?.[0] ?? []);
  return elems.join("/");
}

/** Returns all resource path patterns (e.g. `["orgs/{org_id}/books/{book_id}"]`). */
export function getPatterns(resource: Resource): string[] {
  return allPatternElems(resource).map((elems) => elems.join("/"));
}

/** Returns all parsed or derived resource patterns as path segment arrays. */
export function allPatternElems(resource: Resource): string[][] {
  if (resource.patterns && resource.patterns.length > 0) {
    return resource.patterns;
  }
  if (resource.patternElems.length > 0) {
    return [resource.patternElems];
  }
  return [];
}

/** Appends a unique pattern segment array to a resource, populating `patternElems` if empty. */
export function addPattern(resource: Resource, elems: string[]): void {
  if (elems.length === 0) {
    return;
  }
  if (!resource.patterns) {
    resource.patterns = [];
  }
  const candidate = elems.join("/");
  for (const existing of resource.patterns) {
    if (existing.join("/") === candidate) {
      return;
    }
  }
  resource.patterns.push(elems);
  if (resource.patternElems.length === 0) {
    resource.patternElems = elems;
  }
}

export function collectionName(resource: Resource): string {
  let name = resource.plural;
  if (resource.parents.length > 0) {
    const parent = resource.parents[0].singular;
    if (name.startsWith(parent + "-")) {
      name = name.slice(parent.length + 1);
    }
  }
  return name;
}

export function generatePatternStrings(resource: Resource): string[] {
  // Base pattern without params
  let pattern = `${collectionName(resource)}/{${resource.singular}}`;
  if (resource.parents.length > 0) {
    const parentParts = generatePatternStrings(resource.parents[0]);
    pattern = `${parentParts[0]}/${pattern}`;
  }
  return [pattern];
}
