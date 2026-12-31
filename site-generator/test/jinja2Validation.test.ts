import { describe, it, expect } from "@jest/globals";
import {
  expandCallouts,
  expandTabs,
  formatOpenApiLinterDoc,
  prepareAepMarkdown,
  rewriteBlogMdxImages,
  validateJinja2Tags,
} from "../src/content/aep-markdown";

describe("AEP Markdown Preprocessing & Jinja2 Validation", () => {
  it("does not throw for valid Jinja2 tags", () => {
    const validContent = `
# Test Document

{% tab proto %}
Some proto content
{% tab oas %}
Some OAS content
{% endtabs %}

{% sample 'example.proto', 'token1', 'token2' %}
{% sample 'example.yaml', 'token1' %}
`;

    expect(() => validateJinja2Tags(validContent)).not.toThrow();
  });

  it("throws descriptive error for unsupported Jinja2 tags", () => {
    const invalidContent = `
# Test Document

{% for item in items %}
  {{ item }}
{% endfor %}
`;

    expect(() => validateJinja2Tags(invalidContent)).toThrow(
      "Unsupported Jinja2 tag found",
    );
    expect(() => validateJinja2Tags(invalidContent)).toThrow("{% tab proto %}");
  });

  it("accepts tab tags with optional whitespace-trim dashes", () => {
    const contentWithDash = `
{% tab proto -%}
Proto
{% tab oas -%}
OAS
{% endtabs -%}
`;

    expect(() => validateJinja2Tags(contentWithDash)).not.toThrow();
    const expanded = expandTabs(contentWithDash, "test");
    expect(expanded).toContain('<starlight-tabs data-sync-key="exampleType">');
    expect(expanded).toContain("Protocol Buffers");
    expect(expanded).toContain("OpenAPI 3.0");
  });

  it("validates tags inside prepareAepMarkdown", () => {
    const invalidContent = `# Test\n{% extends "base.html" %}`;
    expect(() => prepareAepMarkdown(invalidContent, "/some/folder")).toThrow(
      "Unsupported Jinja2 tag found",
    );
  });

  it("converts callout paragraphs to Starlight asides without touching code blocks", () => {
    const input = `**Note:** First line
second line.

\`\`\`md
**Note:** Inside a code fence
\`\`\`

**Warning:** Be careful!`;

    const result = expandCallouts(input);
    expect(result).toContain(":::note[Note]\nFirst line\nsecond line.\n:::");
    expect(result).toContain(":::danger[Warning]\nBe careful!\n:::");
    expect(result).toContain("```md\n**Note:** Inside a code fence\n```");
  });

  it("formats OpenAPI linter rules into details sections in one pass", () => {
    const doc = `# Rules for AEP-131

Intro text.

## aep-131-operation-id

Rule details here.

## aep-131-request-body

More details here.`;

    const formatted = formatOpenApiLinterDoc(doc);
    expect(formatted).toContain("Intro text.");
    expect(formatted).toContain("<summary>aep-131-operation-id</summary>");
    expect(formatted).toContain("<summary>aep-131-request-body</summary>");
  });

  it("rewrites MDX blog image imports to plain Markdown images", () => {
    const mdx = `import { Image } from 'astro:assets';
import hero from './aep_300_image.png';

Hello world.

<Image
  src={hero}
  alt="AEP 300 screenshot"
/>`;

    const result = rewriteBlogMdxImages(mdx);
    expect(result).not.toContain("import ");
    expect(result).toContain("![AEP 300 screenshot](/blog/aep_300_image.png)");
  });
});
