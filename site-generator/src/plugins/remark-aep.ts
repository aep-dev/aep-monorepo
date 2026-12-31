import { visit, SKIP } from "unist-util-visit";

const RULE_COLORS: Record<string, string[]> = {
  may: ["font-extrabold", "text-green-700"],
  "may not": ["font-extrabold", "text-green-700"],
  should: ["font-extrabold", "text-yellow-700"],
  "should not": ["font-extrabold", "text-yellow-700"],
  must: ["font-extrabold", "text-red-700"],
  "must not": ["font-extrabold", "text-red-700"],
};

interface RemarkAepOptions {
  /** Force AEP transformations even without `frontmatter.isAEP === true` (useful in tests). */
  alwaysApply?: boolean;
  /** Override edition folder prefix (e.g. `"aep-2026"` or `"."`). */
  editionFolder?: string;
}

function getEditionPrefix(editionFolder?: string): string {
  if (!editionFolder || editionFolder === ".") return "";
  return `/${editionFolder.replace(/^\/|\/$/g, "")}`;
}

function normalizeAepUrl(url: string, editionPrefix: string): string | null {
  // Relative AEP links: ./0123, ./0004.md#section, ./0203#output-only
  const relMatch = url.match(/^\.\/0*(\d+)(?:\.md)?(#.*)?$/);
  if (relMatch) {
    return `${editionPrefix}/${relMatch[1]}${relMatch[2] ?? ""}`;
  }

  // Root-relative numeric AEP links: /123, /0123, /123#section
  const absMatch = url.match(/^\/0*(\d+)(#.*)?$/);
  if (absMatch) {
    return `${editionPrefix}/${absMatch[1]}${absMatch[2] ?? ""}`;
  }

  return null;
}

function splitTextWithAepLinks(
  text: string,
  editionPrefix: string,
): any[] | null {
  // Match either `[label][aep-123]` or standalone `aep-123` / `AEP-123`.
  const pattern = /\[([^\]]+)\]\[aep-(\d+)\]|(?<![\w/.-])(aep-(\d+))\b/gi;
  let lastIndex = 0;
  const nodes: any[] = [];
  let matched = false;

  for (const match of text.matchAll(pattern)) {
    matched = true;
    const index = match.index!;
    if (index > lastIndex) {
      nodes.push({ type: "text", value: text.slice(lastIndex, index) });
    }

    if (match[1] !== undefined && match[2] !== undefined) {
      // [label][aep-123]
      const label = match[1];
      const aepNum = match[2];
      nodes.push({
        type: "link",
        url: `${editionPrefix}/${aepNum}`,
        children: [{ type: "text", value: label }],
      });
    } else if (match[3] !== undefined && match[4] !== undefined) {
      // Standalone aep-123 / AEP-123
      const rawRef = match[3];
      const aepNum = match[4];
      nodes.push({
        type: "link",
        url: `${editionPrefix}/${aepNum}`,
        children: [{ type: "text", value: rawRef }],
      });
    }

    lastIndex = index + match[0].length;
  }

  if (!matched) return null;

  if (lastIndex < text.length) {
    nodes.push({ type: "text", value: text.slice(lastIndex) });
  }

  return nodes;
}

/**
 * AST-safe Remark plugin for AEP documentation:
 * - Normalizes `graphviz` -> `dot` and `ebnf` -> plain code fences
 * - Styles RFC-2119 requirement keywords (`**must**`, `**should**`, `**may**`, etc.)
 * - Rewrites AEP references (`[Create][aep-133]`, standalone `AEP-121`, `[Get](/131)`,
 *   and legacy `./0131.md#anchor` definitions) into edition-aware links without
 *   touching code blocks or inline code.
 */
export default function remarkAep(options: RemarkAepOptions = {}) {
  return (tree: any, file: any) => {
    // Always normalize unsupported fence languages on all docs.
    visit(tree, "code", (node: any) => {
      if (node.lang === "graphviz") {
        node.lang = "dot";
      } else if (node.lang === "ebnf") {
        node.lang = null;
      }
    });

    const frontmatter = file?.data?.astro?.frontmatter ?? {};
    const isAEP = options.alwaysApply || frontmatter.isAEP === true;
    if (!isAEP) return;

    const editionFolder =
      options.editionFolder ??
      (frontmatter.editionFolder as string | undefined);
    const editionPrefix = getEditionPrefix(editionFolder);

    // Style RFC-2119 requirement keywords in bold nodes.
    visit(tree, "strong", (node: any) => {
      if (
        node.children?.length === 1 &&
        node.children[0].type === "text" &&
        node.children[0].value in RULE_COLORS
      ) {
        const keyword = node.children[0].value as string;
        node.data = {
          ...node.data,
          hName: "b",
          hProperties: {
            className: RULE_COLORS[keyword],
          },
        };
      }
    });

    // Normalize relative and numeric AEP links and reference definitions.
    visit(tree, ["link", "definition"], (node: any) => {
      if (typeof node.url !== "string") return;
      const normalized = normalizeAepUrl(node.url, editionPrefix);
      if (normalized) {
        node.url = normalized;
      }
    });

    // Convert `[text][aep-123]` and standalone `AEP-123` in prose text nodes,
    // skipping links, headings, and code.
    visit(tree, (node: any, index: number | undefined, parent: any) => {
      if (
        node.type === "link" ||
        node.type === "linkReference" ||
        node.type === "code" ||
        node.type === "inlineCode" ||
        node.type === "definition"
      ) {
        return SKIP;
      }

      if (node.type === "text" && parent && typeof index === "number") {
        const replacement = splitTextWithAepLinks(node.value, editionPrefix);
        if (replacement) {
          parent.children.splice(index, 1, ...replacement);
          return [SKIP, index + replacement.length];
        }
      }
    });
  };
}
