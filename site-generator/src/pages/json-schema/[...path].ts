import * as fs from "node:fs";
import * as path from "node:path";
import type { APIRoute, GetStaticPaths } from "astro";
import yaml from "js-yaml";
import { getContentSources } from "../../content/sources";

function collectFilesRecursive(dirPath: string): string[] {
  if (!fs.existsSync(dirPath)) return [];
  const results: string[] = [];
  for (const entry of fs.readdirSync(dirPath, { withFileTypes: true })) {
    const fullPath = path.join(dirPath, entry.name);
    if (entry.isDirectory()) {
      results.push(...collectFilesRecursive(fullPath));
    } else if (entry.isFile()) {
      results.push(fullPath);
    }
  }
  return results;
}

export const getStaticPaths: GetStaticPaths = () => {
  const { componentsLocation } = getContentSources();
  if (!componentsLocation) return [];

  const schemaRoot = path.join(componentsLocation, "json_schema");
  const files = collectFilesRecursive(schemaRoot);
  const paths: Array<{
    params: { path: string };
    props: { json: string };
  }> = [];

  for (const filePath of files) {
    try {
      const parsed = yaml.load(fs.readFileSync(filePath, "utf-8")) as {
        $id?: string;
      };
      if (!parsed?.$id) continue;
      const routePath = parsed.$id.replace(
        /^https:\/\/aep\.dev\/json-schema\//,
        "",
      );
      paths.push({
        params: { path: routePath },
        props: { json: JSON.stringify(parsed, null, 2) },
      });
    } catch (err) {
      console.error(`Error loading component schema ${filePath}:`, err);
    }
  }

  return paths;
};

export const GET: APIRoute = ({ props }) => {
  return new Response((props as { json: string }).json, {
    headers: { "Content-Type": "application/json; charset=utf-8" },
  });
};
