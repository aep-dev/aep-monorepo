/**
 * Utility functions for fetching AEP content across editions from Astro's
 * `docs` content collection.
 */

import { getCollection } from "astro:content";

export interface Edition {
  name: string;
  folder: string;
}

export interface AEPContent {
  raw: string;
  frontmatter: Record<string, any>;
  body: string;
}

export interface AepDocEntry {
  id: string;
  body?: string;
  data: Record<string, any>;
}

async function loadDocs(docs?: AepDocEntry[]): Promise<AepDocEntry[]> {
  if (docs) return docs;
  return (await getCollection("docs")) as AepDocEntry[];
}

function getEntryId(aepId: string, edition: Edition): string {
  if (edition.folder === ".") {
    return aepId;
  }
  return `${edition.folder}/${aepId}`;
}

/**
 * Fetches the raw AEP content for a specific edition from the docs collection.
 */
export async function getAEPContent(
  aepId: string,
  edition: Edition,
  docs?: AepDocEntry[],
): Promise<AEPContent | null> {
  if (!/^\d+$/.test(aepId)) {
    return null;
  }

  const allDocs = await loadDocs(docs);
  const entryId = getEntryId(aepId, edition);
  const entry = allDocs.find((doc) => doc.id === entryId && doc.data.isAEP);
  if (!entry) {
    return null;
  }

  const body = entry.body ?? "";
  return {
    raw: body,
    frontmatter: entry.data,
    body,
  };
}

/**
 * Checks if an AEP exists in a given edition.
 */
export async function aepExistsInEdition(
  aepId: string,
  edition: Edition,
  docs?: AepDocEntry[],
): Promise<boolean> {
  if (!/^\d+$/.test(aepId)) {
    return false;
  }
  const allDocs = await loadDocs(docs);
  const entryId = getEntryId(aepId, edition);
  return allDocs.some((doc) => doc.id === entryId && doc.data.isAEP);
}

/**
 * Gets the list of editions where an AEP exists.
 */
export async function getAEPEditions(
  aepId: string,
  allEditions: Edition[],
  docs?: AepDocEntry[],
): Promise<Edition[]> {
  if (!/^\d+$/.test(aepId)) {
    return [];
  }
  const allDocs = await loadDocs(docs);
  const docIds = new Set(allDocs.filter((d) => d.data.isAEP).map((d) => d.id));
  return allEditions.filter((edition) =>
    docIds.has(getEntryId(aepId, edition)),
  );
}

/**
 * Returns all numeric AEP IDs that exist in at least two editions.
 */
export async function getAllComparableAEPIds(
  allEditions: Edition[],
  docs?: AepDocEntry[],
): Promise<string[]> {
  const allDocs = await loadDocs(docs);
  const docIds = new Set(allDocs.filter((d) => d.data.isAEP).map((d) => d.id));
  const editionCounts = new Map<string, number>();

  for (const doc of allDocs) {
    if (!doc.data.isAEP) continue;
    const aepId = doc.data.aepId ?? String(doc.data.id ?? "");
    if (!/^\d+$/.test(aepId)) continue;
    if (editionCounts.has(aepId)) continue;

    let count = 0;
    for (const edition of allEditions) {
      if (docIds.has(getEntryId(aepId, edition))) {
        count++;
      }
    }
    editionCounts.set(aepId, count);
  }

  return Array.from(editionCounts.entries())
    .filter(([, count]) => count >= 2)
    .map(([aepId]) => aepId)
    .sort((a, b) => Number(a) - Number(b));
}
