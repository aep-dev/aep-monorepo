import * as fs from "node:fs";
import * as path from "node:path";
import { pathToFileURL } from "node:url";
import type { Loader, LoaderContext } from "astro/loaders";
import { docsLoader } from "@astrojs/starlight/loaders";
import yaml from "js-yaml";
import { getContentSources, readScopeFile } from "./sources";
import {
  extractTitle,
  formatOpenApiLinterDoc,
  formatProtoLinterDoc,
  prepareAepMarkdown,
  rewriteBlogMdxImages,
  stripLeadingTitle,
} from "./aep-markdown";

type RenderFn = (entry: {
  id: string;
  data: Record<string, unknown>;
  body: string;
  filePath?: string;
  digest?: string;
}) => Promise<{ html: string; metadata?: Record<string, any> }>;

function getSubdirectories(dirPath: string): string[] {
  if (!fs.existsSync(dirPath)) return [];
  return fs
    .readdirSync(dirPath, { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .map((entry) => path.join(dirPath, entry.name))
    .sort();
}

/**
 * Custom Astro Content Layer loader that combines Starlight's local docs
 * (`src/content/docs/`) with external/monorepo AEP, blog, overview, and linter
 * documentation in memory — eliminating the `scripts/generate.ts` pre-build
 * codegen step.
 */
export function aepDocsLoader(): Loader {
  return {
    name: "aep-docs-loader",
    async load(context: LoaderContext) {
      // 1. Load hand-authored local docs (e.g., src/content/docs/index.mdx).
      //    Running this first also clears stale entries from previous runs.
      await docsLoader().load(context);

      const { config, store, parseData, generateDigest, logger } = context;
      const entryTypes = (
        context as LoaderContext & {
          entryTypes: Map<
            string,
            {
              getEntryInfo: (opts: {
                contents: string;
                fileUrl: URL;
              }) => Promise<{ data: Record<string, unknown>; body: string }>;
              getRenderFunction?: (config: unknown) => Promise<RenderFn>;
            }
          >;
        }
      ).entryTypes;

      const mdEntryType = entryTypes.get(".md");
      if (!mdEntryType?.getRenderFunction) {
        throw new Error(
          "Astro markdown entry type not available for aep-docs-loader",
        );
      }

      const renderMarkdown = await mdEntryType.getRenderFunction(config);

      async function upsertMarkdownEntry(opts: {
        id: string;
        data: Record<string, unknown>;
        renderBody: string;
        rawBody?: string;
        filePath?: string;
        sourcePath?: string;
      }) {
        const { id, data, renderBody, rawBody, filePath, sourcePath } = opts;
        const digest = generateDigest(
          JSON.stringify({ id, data, renderBody, rawBody }),
        );
        const parsedData = await parseData({
          id,
          data,
          filePath: sourcePath,
        });
        const rendered = await renderMarkdown({
          id,
          data: parsedData,
          body: renderBody,
          filePath: sourcePath,
          digest,
        });

        store.set({
          id,
          data: parsedData,
          body: rawBody ?? renderBody,
          filePath: filePath ?? `src/content/docs/${id}.md`,
          digest,
          rendered: rendered as any,
        });
      }

      const sources = getContentSources();

      // 2. Overview pages & Blog posts from AEP_LOCATION
      if (sources.aepLocation) {
        const pagesDir = path.join(sources.aepLocation, "pages/general");
        if (fs.existsSync(pagesDir)) {
          const pageFiles = fs
            .readdirSync(pagesDir, { withFileTypes: true })
            .filter((e) => e.isFile() && e.name.endsWith(".md"))
            .sort((a, b) => a.name.localeCompare(b.name));

          for (const file of pageFiles) {
            const fullPath = path.join(pagesDir, file.name);
            const contents = fs.readFileSync(fullPath, "utf-8");
            const title =
              extractTitle(contents) || file.name.replace(".md", "");
            const id = file.name.replace(/\.md$/, "");
            await upsertMarkdownEntry({
              id,
              data: { title, section: "overview" },
              renderBody: stripLeadingTitle(contents),
              sourcePath: fullPath,
            });
          }
        }

        const contributingPath = path.join(
          sources.aepLocation,
          "CONTRIBUTING.md",
        );
        if (fs.existsSync(contributingPath)) {
          const contents = fs.readFileSync(contributingPath, "utf-8");
          const title = extractTitle(contents) || "Contributing";
          await upsertMarkdownEntry({
            id: "contributing",
            data: { title, section: "overview" },
            renderBody: stripLeadingTitle(contents),
            sourcePath: contributingPath,
          });
        }

        // Blog posts (both .md and simple image-importing .mdx)
        const blogDir = path.join(sources.aepLocation, "blog");
        if (fs.existsSync(blogDir)) {
          const blogFiles = fs
            .readdirSync(blogDir, { withFileTypes: true })
            .filter(
              (e) =>
                e.isFile() &&
                (e.name.endsWith(".md") || e.name.endsWith(".mdx")),
            )
            .sort((a, b) => a.name.localeCompare(b.name));

          for (const file of blogFiles) {
            const fullPath = path.join(blogDir, file.name);
            const rawFile = fs.readFileSync(fullPath, "utf-8");
            const { data: frontmatter, body } = await mdEntryType.getEntryInfo({
              contents: rawFile,
              fileUrl: pathToFileURL(fullPath),
            });

            const renderBody = file.name.endsWith(".mdx")
              ? rewriteBlogMdxImages(body)
              : body;
            const slug = file.name.replace(/\.(md|mdx)$/, "");
            const id = `blog/${slug}`;

            await upsertMarkdownEntry({
              id,
              data: { ...frontmatter },
              renderBody,
              rawBody: renderBody,
              // starlight-blog discovers posts by checking filePath relative to src/content/docs/
              filePath: `src/content/docs/blog/${file.name}`,
              sourcePath: fullPath,
            });
          }
        }
      } else {
        logger.warn(
          "AEP_LOCATION is not configured or does not exist; skipping overview, blog, and latest AEP pages.",
        );
      }

      // 3. AEP Editions (driven by aep-editions.json)
      for (const edition of sources.editions) {
        if (!edition.dir) {
          logger.info(
            `Skipping edition "${edition.name}" (${edition.envVar} not configured).`,
          );
          continue;
        }

        const generalDir = path.join(edition.dir, "aep/general");
        if (!fs.existsSync(generalDir)) continue;

        const scope = readScopeFile(edition.dir);
        const categoryMap = new Map(
          scope.categories.map((cat, idx) => [
            cat.code,
            { title: cat.title, order: idx },
          ]),
        );

        for (const folder of getSubdirectories(generalDir)) {
          const mdPath = path.join(folder, "aep.md.j2");
          const yamlPath = path.join(folder, "aep.yaml");
          if (!fs.existsSync(mdPath) || !fs.existsSync(yamlPath)) continue;

          try {
            const rawMd = fs.readFileSync(mdPath, "utf-8");
            const meta = yaml.load(
              fs.readFileSync(yamlPath, "utf-8"),
            ) as Record<string, any>;

            const categoryCode: string | undefined = meta.placement?.category;
            if (!categoryCode || !categoryMap.has(categoryCode)) {
              continue;
            }

            const categoryInfo = categoryMap.get(categoryCode)!;
            const aepIdStr = String(meta.id);
            const idPrefix =
              edition.folder === "."
                ? `aep-${aepIdStr}`
                : `${edition.folder}-${aepIdStr}`;

            const { title, rawBody, renderable } = prepareAepMarkdown(
              rawMd,
              folder,
              idPrefix,
            );

            const entryId =
              edition.folder === "."
                ? aepIdStr
                : `${edition.folder}/${aepIdStr}`;

            const aepSlug = typeof meta.slug === "string" ? meta.slug : "";
            const { slug: _ignoredSlug, ...restMeta } = meta;

            await upsertMarkdownEntry({
              id: entryId,
              data: {
                ...restMeta,
                title,
                prev: false,
                next: false,
                isAEP: true,
                id: Number(meta.id),
                aepId: aepIdStr,
                aepSlug,
                edition: edition.name,
                editionFolder: edition.folder,
                category: categoryCode,
                categoryTitle: categoryInfo.title,
                categoryOrder: categoryInfo.order,
                order: meta.placement?.order ?? 0,
                state: meta.state,
              },
              renderBody: renderable,
              rawBody,
              filePath: `src/content/docs/${entryId}.md`,
              sourcePath: mdPath,
            });
          } catch (err) {
            logger.warn(
              `Failed to load AEP from ${folder} (${edition.name}): ${err}`,
            );
          }
        }
      }

      // 4. Website tooling page (site-generator/README.md)
      const websiteReadmePath = path.resolve(process.cwd(), "README.md");
      if (fs.existsSync(websiteReadmePath)) {
        const contents = fs.readFileSync(websiteReadmePath, "utf-8");
        const title = extractTitle(contents) || "Website";
        await upsertMarkdownEntry({
          id: "tooling/website",
          data: { title, section: "tooling", sidebarLabel: "Website" },
          renderBody: stripLeadingTitle(contents),
          sourcePath: websiteReadmePath,
        });
      }

      // 5. Protobuf Linter (api-linter)
      if (sources.apiLinterLocation) {
        const readmePath = path.join(sources.apiLinterLocation, "README.md");
        if (fs.existsSync(readmePath)) {
          const contents = fs.readFileSync(readmePath, "utf-8");
          await upsertMarkdownEntry({
            id: "tooling/linter",
            data: { title: "Protobuf Linter", section: "tooling-linter" },
            renderBody: stripLeadingTitle(contents),
            sourcePath: readmePath,
          });
        }

        const rulesRoot = path.join(sources.apiLinterLocation, "docs/rules");
        for (const aepFolder of getSubdirectories(rulesRoot)) {
          const aepNum = path.basename(aepFolder);
          const ruleFiles = fs
            .readdirSync(aepFolder, { withFileTypes: true })
            .filter(
              (e) =>
                e.isFile() &&
                e.name.endsWith(".md") &&
                !e.name.endsWith("index.md"),
            )
            .sort((a, b) => a.name.localeCompare(b.name));

          if (ruleFiles.length === 0) continue;

          const parsedRules: Array<{ title: string; body: string }> = [];
          for (const ruleFile of ruleFiles) {
            const fullPath = path.join(aepFolder, ruleFile.name);
            const raw = fs.readFileSync(fullPath, "utf-8");
            const { body } = await mdEntryType.getEntryInfo({
              contents: raw,
              fileUrl: pathToFileURL(fullPath),
            });
            const title =
              extractTitle(body) || ruleFile.name.replace(".md", "");
            parsedRules.push({ title, body });
          }

          await upsertMarkdownEntry({
            id: `tooling/linter/rules/${aepNum}`,
            data: {
              title: `AEP-${aepNum} Linter Rules`,
              section: "linter-rule",
              ruleAep: aepNum,
            },
            renderBody: formatProtoLinterDoc(parsedRules),
            sourcePath: path.join(aepFolder, "index.md"),
          });
        }
      }

      // 6. OpenAPI Linter (aep-openapi-linter)
      if (sources.openapiLinterLocation) {
        const docsDir = path.join(sources.openapiLinterLocation, "docs");
        const ruleFiles = fs.existsSync(docsDir)
          ? fs
              .readdirSync(docsDir)
              .filter((f) => /^\d{4}\.md$/.test(f))
              .sort()
          : [];

        if (ruleFiles.length > 0) {
          const readmePath = path.join(
            sources.openapiLinterLocation,
            "README.md",
          );
          if (fs.existsSync(readmePath)) {
            const contents = fs.readFileSync(readmePath, "utf-8");
            await upsertMarkdownEntry({
              id: "tooling/openapi-linter",
              data: {
                title: "OpenAPI Linter",
                section: "tooling-openapi-linter",
              },
              renderBody: stripLeadingTitle(contents),
              sourcePath: readmePath,
            });
          }

          for (const file of ruleFiles) {
            const aepNum = file.replace(/\.md$/, "");
            const fullPath = path.join(docsDir, file);
            const raw = fs.readFileSync(fullPath, "utf-8");

            await upsertMarkdownEntry({
              id: `tooling/openapi-linter/rules/${aepNum}`,
              data: {
                title: `AEP-${aepNum} Linter Rules`,
                section: "openapi-linter-rule",
                ruleAep: aepNum,
              },
              renderBody: formatOpenApiLinterDoc(raw),
              sourcePath: fullPath,
            });
          }
        }
      }
    },
  };
}
