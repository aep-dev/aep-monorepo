import { describe, it, expect } from "@jest/globals";
import { createMarkdownProcessor } from "@astrojs/markdown-remark";
import remarkAep from "../src/plugins/remark-aep";

async function renderAep(
  markdown: string,
  editionFolder: string = ".",
): Promise<string> {
  const processor = await createMarkdownProcessor({
    remarkPlugins: [[remarkAep, { alwaysApply: true, editionFolder }]],
  });
  const result = await processor.render(markdown);
  return result.code;
}

describe("remarkAep plugin", () => {
  it("converts [text][aep-123] references into edition-aware links", async () => {
    const md = `See the [Create][aep-133] method and [List][aep-132].`;

    const latestHtml = await renderAep(md, ".");
    expect(latestHtml).toContain('<a href="/133">Create</a>');
    expect(latestHtml).toContain('<a href="/132">List</a>');

    const editionHtml = await renderAep(md, "aep-2026");
    expect(editionHtml).toContain('<a href="/aep-2026/133">Create</a>');
    expect(editionHtml).toContain('<a href="/aep-2026/132">List</a>');
  });

  it("converts standalone AEP references (case-insensitive)", async () => {
    const md = `This relates to aep-123, aep-456, and AEP-789.`;

    const latestHtml = await renderAep(md, ".");
    expect(latestHtml).toContain('<a href="/123">aep-123</a>');
    expect(latestHtml).toContain('<a href="/456">aep-456</a>');
    expect(latestHtml).toContain('<a href="/789">AEP-789</a>');

    const editionHtml = await renderAep(md, "aep-2026");
    expect(editionHtml).toContain('<a href="/aep-2026/789">AEP-789</a>');
  });

  it("rewrites plain numeric AEP links and legacy relative definitions", async () => {
    const md = `See [Create](/133), [resource type], and [field case].

[resource type]: ./0004
[field case]: ./0140.md#case`;

    const latestHtml = await renderAep(md, ".");
    expect(latestHtml).toContain('<a href="/133">Create</a>');
    expect(latestHtml).toContain('<a href="/4">resource type</a>');
    expect(latestHtml).toContain('<a href="/140#case">field case</a>');

    const editionHtml = await renderAep(md, "aep-2026");
    expect(editionHtml).toContain('<a href="/aep-2026/133">Create</a>');
    expect(editionHtml).toContain('<a href="/aep-2026/4">resource type</a>');
    expect(editionHtml).toContain(
      '<a href="/aep-2026/140#case">field case</a>',
    );
  });

  it("does not touch non-AEP links or code blocks", async () => {
    const md = `Visit [docs](/docs/getting-started) and \`aep-131\` inline.

\`\`\`proto
// AEP-131 must not be rewritten inside code fences
message Book {}
\`\`\``;

    const html = await renderAep(md, "aep-2026");
    expect(html).toContain('<a href="/docs/getting-started">docs</a>');
    expect(html).toContain("<code>aep-131</code>");
    expect(html).not.toContain('href="/aep-2026/131"');
  });

  it("styles RFC-2119 requirement keywords in bold", async () => {
    const md = `APIs **must** validate input, **should not** leak errors, and **may** cache results.`;

    const html = await renderAep(md, ".");
    expect(html).toContain('<b class="font-extrabold text-red-700">must</b>');
    expect(html).toContain(
      '<b class="font-extrabold text-yellow-700">should not</b>',
    );
    expect(html).toContain('<b class="font-extrabold text-green-700">may</b>');
  });
});
