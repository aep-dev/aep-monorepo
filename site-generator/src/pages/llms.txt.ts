import type { APIRoute } from "astro";
import { getCollection } from "astro:content";
import { buildLLMsTxt } from "../content/aep-markdown";

export const GET: APIRoute = async () => {
  const docs = await getCollection("docs");
  const latestAeps = docs
    .filter((doc) => doc.data.isAEP && doc.data.editionFolder === ".")
    .map((doc) => ({
      id: doc.data.aepId ?? String(doc.data.id ?? doc.id),
      title: doc.data.title,
      body: doc.body ?? "",
    }));

  const body = buildLLMsTxt(latestAeps);
  return new Response(body, {
    headers: { "Content-Type": "text/plain; charset=utf-8" },
  });
};
