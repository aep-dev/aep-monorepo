import * as fs from "node:fs";
import * as path from "node:path";
import type { APIRoute, GetStaticPaths } from "astro";
import { getContentSources } from "../../content/sources";

const MIME_TYPES: Record<string, string> = {
  ".png": "image/png",
  ".jpg": "image/jpeg",
  ".jpeg": "image/jpeg",
  ".gif": "image/gif",
  ".svg": "image/svg+xml",
  ".webp": "image/webp",
};

export const getStaticPaths: GetStaticPaths = () => {
  const { aepLocation } = getContentSources();
  if (!aepLocation) return [];

  const blogDir = path.join(aepLocation, "blog");
  if (!fs.existsSync(blogDir)) return [];

  return fs
    .readdirSync(blogDir, { withFileTypes: true })
    .filter(
      (entry) =>
        entry.isFile() &&
        !entry.name.endsWith(".md") &&
        !entry.name.endsWith(".mdx"),
    )
    .map((entry) => ({
      params: { asset: entry.name },
      props: { filePath: path.join(blogDir, entry.name) },
    }));
};

export const GET: APIRoute = ({ params, props }) => {
  const { filePath } = props as { filePath: string };
  const ext = path.extname(params.asset ?? "").toLowerCase();
  const contentType = MIME_TYPES[ext] ?? "application/octet-stream";
  const bytes = fs.readFileSync(filePath);
  return new Response(bytes, {
    headers: { "Content-Type": contentType },
  });
};
