import { describe, it, expect } from "@jest/globals";
import {
  buildSiteStructureFromDocs,
  createEmptySiteStructure,
  getLatestEditionName,
  type DocEntryLike,
} from "../src/utils/site-structure";

describe("Site Structure from Docs Collection", () => {
  it("creates an empty site structure", () => {
    const siteStructure = createEmptySiteStructure();
    expect(siteStructure.overview.pages.length).toBe(0);
    expect(Object.keys(siteStructure.aeps.editions).length).toBe(0);
    expect(siteStructure.tooling.pages.length).toBe(0);
  });

  it("derives overview, tooling, linter rules, and sorted AEP editions", () => {
    const entries: DocEntryLike[] = [
      {
        id: "contributing",
        data: { title: "Contributing", section: "overview" },
      },
      { id: "adopting", data: { title: "Adopting", section: "overview" } },
      { id: "faq", data: { title: "FAQ", section: "overview" } },
      {
        id: "tooling/website",
        data: {
          title: "AEP Site Generator",
          section: "tooling",
          sidebarLabel: "Website",
        },
      },
      {
        id: "tooling/linter/rules/0131",
        data: {
          title: "AEP-0131 Linter Rules",
          section: "linter-rule",
          ruleAep: "0131",
        },
      },
      {
        id: "tooling/openapi-linter/rules/0132",
        data: {
          title: "AEP-0132 Linter Rules",
          section: "openapi-linter-rule",
          ruleAep: "0132",
        },
      },
      {
        id: "131",
        data: {
          title: "Get",
          isAEP: true,
          id: 131,
          aepId: "131",
          aepSlug: "get",
          edition: "aep-2028-preview",
          editionFolder: ".",
          category: "standard-methods",
          categoryTitle: "Standard Methods",
          categoryOrder: 1,
          order: 10,
          state: "approved",
        },
      },
      {
        id: "1",
        data: {
          title: "Purpose",
          isAEP: true,
          id: 1,
          aepId: "1",
          aepSlug: "purpose",
          edition: "aep-2028-preview",
          editionFolder: ".",
          category: "meta",
          categoryTitle: "Meta",
          categoryOrder: 0,
          order: 1,
          state: "approved",
        },
      },
      {
        id: "aep-2026/1",
        data: {
          title: "Purpose (2026)",
          isAEP: true,
          id: 1,
          aepId: "1",
          aepSlug: "purpose",
          edition: "aep-2026",
          editionFolder: "aep-2026",
          category: "meta",
          categoryTitle: "Meta",
          categoryOrder: 0,
          order: 1,
          state: "reviewing",
        },
      },
    ];

    const siteStructure = buildSiteStructureFromDocs(entries);

    // Overview pages sorted alphabetically with contributing last
    expect(siteStructure.overview.pages.map((p) => p.link)).toEqual([
      "adopting",
      "faq",
      "contributing",
    ]);

    // Tooling & linters
    expect(siteStructure.tooling.pages).toEqual([
      { label: "Website", link: "tooling/website" },
    ]);
    expect(siteStructure.tooling.linterRules).toEqual(["0131"]);
    expect(siteStructure.tooling.openAPILinterRules).toEqual(["0132"]);

    // Latest edition detection
    expect(getLatestEditionName(siteStructure)).toBe("aep-2028-preview");

    // Category ordering and AEP metadata per edition
    const latest = siteStructure.aeps.editions["aep-2028-preview"];
    expect(latest.categories.map((c) => c.code)).toEqual([
      "meta",
      "standard-methods",
    ]);
    expect(latest.categories[0].aeps[0].status).toBe("approved");

    const ed2026 = siteStructure.aeps.editions["aep-2026"];
    expect(ed2026.folder).toBe("aep-2026");
    expect(ed2026.categories[0].aeps[0].title).toBe("Purpose (2026)");
    expect(ed2026.categories[0].aeps[0].status).toBe("reviewing");
  });
});
