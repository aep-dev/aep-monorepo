import * as fs from "node:fs";
import * as path from "node:path";
import sampleCode from "../components/utils/sample";

const CALLOUT_MAP: Record<string, { type: string; title: string }> = {
  Important: { type: "caution", title: "Important" },
  Note: { type: "note", title: "Note" },
  "TL;DR": { type: "tip", title: "TL;DR" },
  Warning: { type: "danger", title: "Warning" },
  Summary: { type: "tip", title: "Summary" },
};

const SUPPORTED_JINJA_TAGS = [
  /^tab\s+proto\s*-?$/,
  /^tab\s+oas\s*-?$/,
  /^endtabs\s*-?$/,
  /^sample\s+/,
];

/**
 * Extracts the first H1 heading from markdown content.
 */
export function extractTitle(contents: string): string {
  const match = contents.match(/^# (.+)$/m);
  if (!match) return "";
  return match[1].trim().replaceAll(":", "-").replaceAll("`", "");
}

/**
 * Removes the first H1 heading so Starlight does not render a duplicate title.
 */
export function stripLeadingTitle(contents: string): string {
  return contents.replace(/^# .*\r?\n?/, "");
}

/**
 * Validates that an AEP markdown template only uses supported Jinja2 tags.
 */
export function validateJinja2Tags(contents: string): void {
  const jinja2Regex = /\{%\s*([^%]+?)\s*%\}/g;
  for (const match of contents.matchAll(jinja2Regex)) {
    const tagContent = match[1].trim();
    const isSupported = SUPPORTED_JINJA_TAGS.some((pattern) =>
      pattern.test(tagContent),
    );
    if (!isSupported) {
      throw new Error(
        `Unsupported Jinja2 tag found: {% ${tagContent} %}\n` +
          `Only the following tags are supported:\n` +
          `  - {% tab proto %}\n` +
          `  - {% tab oas %}\n` +
          `  - {% endtabs %}\n` +
          `  - {% sample ... %}`,
      );
    }
  }
}

/**
 * Expands `{% sample 'file', 'token1'[, 'token2'] %}` directives into standard
 * fenced code blocks so Starlight's Expressive Code highlights them natively.
 */
export function expandSamples(contents: string, folder: string): string {
  const sampleRegex =
    /\{%\s*sample\s+'([^']+)'\s*,\s*'([^']+)'(?:\s*,\s*'([^']+)')?\s*-?%\}/g;

  return contents.replace(
    sampleRegex,
    (fullMatch, filename: string, token1: string, token2?: string) => {
      if (!filename.endsWith("proto") && !filename.endsWith("yaml")) {
        return fullMatch;
      }

      const filePath = path.join(folder, filename);
      const source = fs.readFileSync(filePath, "utf-8");
      const sampleType = filename.endsWith("proto") ? "protobuf" : "yml";
      const fenceLang = filename.endsWith("proto") ? "protobuf" : "yaml";
      const snippet = sampleCode(source, sampleType, token1, token2 ?? "");
      return `\`\`\`${fenceLang}\n${snippet.trimEnd()}\n\`\`\``;
    },
  );
}

/**
 * Converts `**Note:**`, `**Warning:**`, `**Important:**`, `**Summary:**`, and
 * `**TL;DR:**` paragraphs outside fenced code blocks into Starlight native
 * `:::aside` directives.
 */
export function expandCallouts(contents: string): string {
  const lines = contents.split("\n");
  const out: string[] = [];
  let inCodeFence = false;
  let i = 0;

  while (i < lines.length) {
    const line = lines[i];

    if (/^```/.test(line.trimStart())) {
      inCodeFence = !inCodeFence;
      out.push(line);
      i++;
      continue;
    }

    if (!inCodeFence) {
      const match = line.match(
        /^\*\*(Note|Warning|Important|Summary|TL;DR):\*\*\s*(.*)$/,
      );
      if (match) {
        const aside = CALLOUT_MAP[match[1]];
        const bodyLines = [match[2]];
        i++;
        while (
          i < lines.length &&
          lines[i].trim() !== "" &&
          !/^\{%/.test(lines[i].trim())
        ) {
          bodyLines.push(lines[i]);
          i++;
        }
        out.push("");
        out.push(`:::${aside.type}[${aside.title}]`);
        out.push(bodyLines.join("\n").trim());
        out.push(":::");
        out.push("");
        continue;
      }
    }

    out.push(line);
    i++;
  }

  return out.join("\n");
}

/**
 * Expands `{% tab proto %} ... {% tab oas %} ... {% endtabs %}` blocks into
 * `<starlight-tabs>` HTML wrappers while keeping the inner content as plain
 * Markdown (surrounded by blank lines so CommonMark parses it normally).
 */
export function expandTabs(contents: string, idPrefix = "aep"): string {
  const tabRegex =
    /\{%\s*tab\s+proto\s*-?%\}([\s\S]*?)\{%\s*tab\s+oas\s*-?%\}([\s\S]*?)\{%\s*endtabs\s*-?%\}/g;

  let tabIndex = 0;

  return contents.replace(
    tabRegex,
    (_match, protoContent: string, oasContent: string) => {
      const protoId = `${idPrefix}-tab-${tabIndex}`;
      const protoPanelId = `${idPrefix}-panel-${tabIndex}`;
      tabIndex++;
      const oasId = `${idPrefix}-tab-${tabIndex}`;
      const oasPanelId = `${idPrefix}-panel-${tabIndex}`;
      tabIndex++;

      return [
        "",
        '<starlight-tabs data-sync-key="exampleType">',
        `<div class="tablist-wrapper not-content"><ul role="tablist"><li role="presentation" class="tab"><a role="tab" href="#${protoPanelId}" id="${protoId}" aria-selected="true" tabindex="0">Protocol Buffers</a></li><li role="presentation" class="tab"><a role="tab" href="#${oasPanelId}" id="${oasId}" aria-selected="false" tabindex="-1">OpenAPI 3.0</a></li></ul></div>`,
        `<div id="${protoPanelId}" aria-labelledby="${protoId}" role="tabpanel">`,
        "",
        protoContent.trim(),
        "",
        "</div>",
        `<div id="${oasPanelId}" aria-labelledby="${oasId}" role="tabpanel" hidden>`,
        "",
        oasContent.trim(),
        "",
        "</div>",
        "<starlight-tabs-restore></starlight-tabs-restore>",
        "</starlight-tabs>",
        "",
      ].join("\n");
    },
  );
}

/**
 * Prepares an AEP markdown template (`aep.md.j2`) for rendering through Astro's
 * Markdown pipeline, and also returns the clean raw body for `llms.txt` and the
 * edition diff viewer.
 */
export function prepareAepMarkdown(
  rawContents: string,
  folder: string,
  idPrefix = "aep",
): { title: string; rawBody: string; renderable: string } {
  validateJinja2Tags(rawContents);
  const title = extractTitle(rawContents);
  const withoutTitle = stripLeadingTitle(rawContents);
  const rawBody = withoutTitle.trim();

  let renderable = expandSamples(withoutTitle, folder);
  renderable = expandCallouts(renderable);
  renderable = expandTabs(renderable, idPrefix);

  return { title, rawBody, renderable };
}

/**
 * Formats an array of AEP entries into a single `llms.txt` document sorted by
 * numeric AEP ID.
 */
export function buildLLMsTxt(
  aeps: Array<{ id: string | number; title: string; body: string }>,
): string {
  const sorted = [...aeps].sort(
    (a, b) => parseInt(String(a.id), 10) - parseInt(String(b.id), 10),
  );

  return sorted
    .map((aep) => {
      const cleaned = aep.body.replace(/<!--[\s\S]*?-->/g, "").trim();
      return `# AEP-${aep.id} ${aep.title}\n\n${cleaned}`;
    })
    .join("\n\n---\n\n");
}

/**
 * Formats a single OpenAPI linter rule file (`docs/XXXX.md`) by wrapping each
 * `## rule` section in a collapsible `<details>` block in one pass.
 */
export function formatOpenApiLinterDoc(contents: string): string {
  const h2Pattern = /^## (.+)$/gm;
  const matches = Array.from(contents.matchAll(h2Pattern));

  if (matches.length === 0) {
    const title = extractTitle(contents) || "Rules";
    const body = stripLeadingTitle(contents).trim();
    return `<details>\n<summary>${title}</summary>\n\n${body}\n\n</details>\n`;
  }

  const preamble = contents.slice(0, matches[0].index!).trim();
  const sections = matches.map((match, idx) => {
    const title = match[1].trim();
    const start = match.index! + match[0].length;
    const end =
      idx < matches.length - 1 ? matches[idx + 1].index! : contents.length;
    const sectionBody = contents.slice(start, end).trim();
    return `<details>\n<summary>${title}</summary>\n\n# ${title}\n\n${sectionBody}\n\n</details>`;
  });

  return `${preamble ? `${preamble}\n\n` : ""}${sections.join("\n\n")}\n`;
}

/**
 * Combines individual Protobuf linter rule markdown files for a given AEP into
 * a single page with collapsible `<details>` sections.
 */
export function formatProtoLinterDoc(
  rules: Array<{ title: string; body: string }>,
): string {
  return (
    rules
      .map(
        (rule) =>
          `<details>\n<summary>${rule.title}</summary>\n\n${rule.body.trim()}\n\n</details>`,
      )
      .join("\n\n") + "\n"
  );
}

/**
 * Rewrites simple MDX blog posts that only import local images with
 * `astro:assets`'s `<Image>` component into plain Markdown image syntax pointing
 * at `/blog/<filename>`.
 */
export function rewriteBlogMdxImages(contents: string): string {
  const imageImports = new Map<string, string>();

  let result = contents.replace(
    /^import\s+\{\s*Image\s*\}\s+from\s+['"]astro:assets['"];?\s*$/gm,
    "",
  );

  result = result.replace(
    /^import\s+(\w+)\s+from\s+['"]\.\/([^'"]+)['"];?\s*$/gm,
    (_m, varName: string, filename: string) => {
      imageImports.set(varName, filename);
      return "";
    },
  );

  result = result.replace(
    /<Image\s+([\s\S]*?)\/>/g,
    (fullMatch, attrs: string) => {
      const srcMatch = attrs.match(/src=\{(\w+)\}/);
      const altMatch = attrs.match(/alt=["']([^"']*)["']/);
      if (!srcMatch) return fullMatch;
      const filename = imageImports.get(srcMatch[1]);
      if (!filename) return fullMatch;
      const alt = altMatch ? altMatch[1] : "";
      return `![${alt}](/blog/${filename})`;
    },
  );

  return result.trimStart();
}
