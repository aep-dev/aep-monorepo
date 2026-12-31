import { getCollection } from "astro:content";
import {
  buildSiteStructureFromDocs,
  type SiteStructure,
} from "./site-structure";

export async function getSiteStructure(): Promise<SiteStructure> {
  const docs = await getCollection("docs");
  return buildSiteStructureFromDocs(docs);
}
