import * as fs from "node:fs";
import * as path from "node:path";
import yaml from "js-yaml";
import editionsConfig from "../../aep-editions.json";

export interface EditionSource {
  name: string;
  folder: string;
  envVar: string;
  dir: string;
}

export interface ContentSources {
  aepLocation: string;
  apiLinterLocation: string;
  openapiLinterLocation: string;
  componentsLocation: string;
  editions: EditionSource[];
}

export interface ScopeCategory {
  code: string;
  title: string;
}

export interface ScopeFile {
  categories: ScopeCategory[];
}

function resolveExistingDir(candidate?: string): string {
  if (!candidate) return "";
  const resolved = path.resolve(candidate);
  return fs.existsSync(resolved) ? resolved : "";
}

/**
 * Resolves external and in-monorepo content directories from environment
 * variables, with automatic detection of the sibling `../api-linter` directory
 * in the monorepo.
 */
export function getContentSources(cwd: string = process.cwd()): ContentSources {
  const aepLocation = resolveExistingDir(process.env.AEP_LOCATION);

  let apiLinterLocation = resolveExistingDir(process.env.AEP_LINTER_LOC);
  if (!apiLinterLocation) {
    const monorepoLinter = path.resolve(cwd, "../api-linter");
    if (fs.existsSync(path.join(monorepoLinter, "docs/rules"))) {
      apiLinterLocation = monorepoLinter;
    }
  }

  const openapiLinterLocation = resolveExistingDir(
    process.env.AEP_OPENAPI_LINTER_LOC,
  );
  const componentsLocation = resolveExistingDir(process.env.AEP_COMPONENTS_LOC);

  const editions: EditionSource[] = editionsConfig.editions.map((edition) => {
    const envVar =
      (edition as { envVar?: string }).envVar ??
      (edition.folder === "." ? "AEP_LOCATION" : "");
    const dir = envVar ? resolveExistingDir(process.env[envVar]) : "";
    return {
      name: edition.name,
      folder: edition.folder,
      envVar,
      dir,
    };
  });

  return {
    aepLocation,
    apiLinterLocation,
    openapiLinterLocation,
    componentsLocation,
    editions,
  };
}

export function readScopeFile(repoDir: string): ScopeFile {
  const scopePath = path.join(repoDir, "aep/general/scope.yaml");
  const contents = fs.readFileSync(scopePath, "utf-8");
  return yaml.load(contents) as ScopeFile;
}

/**
 * Computes slug -> AEP ID redirects for the latest edition directly from
 * `aep.yaml` metadata so `astro.config.mjs` does not need a pre-generated JSON
 * file.
 */
export function loadAepRedirects(
  cwd: string = process.cwd(),
): Record<string, string> {
  const { aepLocation } = getContentSources(cwd);
  if (!aepLocation) return {};

  const generalDir = path.join(aepLocation, "aep/general");
  if (!fs.existsSync(generalDir)) return {};

  const scope = readScopeFile(aepLocation);
  const validCategories = new Set(scope.categories.map((c) => c.code));
  const redirects: Record<string, string> = {};

  for (const entry of fs.readdirSync(generalDir, { withFileTypes: true })) {
    if (!entry.isDirectory()) continue;
    const yamlPath = path.join(generalDir, entry.name, "aep.yaml");
    if (!fs.existsSync(yamlPath)) continue;

    try {
      const meta = yaml.load(fs.readFileSync(yamlPath, "utf-8")) as {
        id?: number | string;
        slug?: string;
        placement?: { category?: string };
      };
      if (
        meta?.id !== undefined &&
        meta.slug &&
        meta.placement?.category &&
        validCategories.has(meta.placement.category)
      ) {
        redirects[`/${meta.slug}`] = `/${meta.id}`;
      }
    } catch {
      // Ignore malformed AEP metadata when collecting redirects.
    }
  }

  return redirects;
}
