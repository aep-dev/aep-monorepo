import { isLatestEdition } from "./versions";

export interface PageItem {
  label: string;
  link: string;
}

export interface AEPItem {
  id: string;
  title: string;
  slug: string;
  status?: string;
  category: string;
  order: number;
}

export interface AEPCategory {
  code: string;
  title: string;
  aeps: AEPItem[];
}

export interface SectionMetadata {
  label: string;
  icon: string;
  id: string;
  link: string;
}

export interface OverviewSection {
  metadata: SectionMetadata;
  pages: PageItem[];
}

export interface ToolingSection {
  metadata: SectionMetadata;
  pages: PageItem[];
  linterRules?: string[];
  openAPILinterRules?: string[];
}

export interface Edition {
  name: string;
  folder?: string;
  categories: AEPCategory[];
}

export interface AEPsSection {
  metadata: SectionMetadata;
  editions: {
    [editionName: string]: Edition;
  };
}

export interface BlogSection {
  metadata: SectionMetadata;
}

export interface SiteStructure {
  overview: OverviewSection;
  aeps: AEPsSection;
  tooling: ToolingSection;
  blog: BlogSection;
}

export interface DocEntryLike {
  id: string;
  data: {
    title?: string;
    isAEP?: boolean;
    id?: number;
    aepId?: string;
    aepSlug?: string;
    edition?: string;
    editionFolder?: string;
    category?: string;
    categoryTitle?: string;
    categoryOrder?: number;
    order?: number;
    state?: string;
    section?: string;
    sidebarLabel?: string;
    ruleAep?: string;
  };
}

export function createEmptySiteStructure(): SiteStructure {
  return {
    overview: {
      metadata: {
        label: "Overview",
        icon: "bars",
        id: "overview",
        link: "1",
      },
      pages: [],
    },
    aeps: {
      metadata: {
        label: "AEPs",
        icon: "open-book",
        id: "aeps",
        link: "/aep_list",
      },
      editions: {},
    },
    tooling: {
      metadata: {
        label: "Tooling",
        icon: "puzzle",
        id: "tooling",
        link: "/tooling-and-ecosystem",
      },
      pages: [],
    },
    blog: {
      metadata: {
        label: "Blog",
        icon: "document",
        id: "blog",
        link: "/blog",
      },
    },
  };
}

/**
 * Derives the navigation and edition structure directly from Astro's `docs`
 * content collection — eliminating `generated/site-structure.json`.
 */
export function buildSiteStructureFromDocs(
  entries: DocEntryLike[],
): SiteStructure {
  const siteStructure = createEmptySiteStructure();

  const overviewPages: PageItem[] = [];
  const toolingPages: PageItem[] = [];
  const linterRules: string[] = [];
  const openAPILinterRules: string[] = [];

  type CategoryBucket = {
    code: string;
    title: string;
    categoryOrder: number;
    aeps: AEPItem[];
  };
  const editionsMap = new Map<
    string,
    {
      name: string;
      folder?: string;
      categories: Map<string, CategoryBucket>;
    }
  >();

  for (const entry of entries) {
    const data = entry.data;

    if (data.section === "overview") {
      overviewPages.push({
        label: data.sidebarLabel ?? data.title ?? entry.id,
        link: entry.id,
      });
      continue;
    }

    if (data.section === "tooling") {
      toolingPages.push({
        label: data.sidebarLabel ?? data.title ?? entry.id,
        link: entry.id,
      });
      continue;
    }

    if (data.section === "linter-rule" && data.ruleAep) {
      linterRules.push(data.ruleAep);
      continue;
    }

    if (data.section === "openapi-linter-rule" && data.ruleAep) {
      openAPILinterRules.push(data.ruleAep);
      continue;
    }

    if (data.isAEP && data.edition && data.category) {
      let editionBucket = editionsMap.get(data.edition);
      if (!editionBucket) {
        editionBucket = {
          name: data.edition,
          folder: data.editionFolder,
          categories: new Map(),
        };
        editionsMap.set(data.edition, editionBucket);
      }

      let catBucket = editionBucket.categories.get(data.category);
      if (!catBucket) {
        catBucket = {
          code: data.category,
          title: data.categoryTitle ?? data.category,
          categoryOrder: data.categoryOrder ?? Number.MAX_SAFE_INTEGER,
          aeps: [],
        };
        editionBucket.categories.set(data.category, catBucket);
      }

      const aepId = data.aepId ?? String(data.id ?? entry.id.split("/").pop());
      catBucket.aeps.push({
        id: aepId,
        title: data.title ?? `AEP-${aepId}`,
        slug: data.aepSlug ?? "",
        status: data.state,
        category: data.category,
        order: data.order ?? 0,
      });
    }
  }

  // Sort overview pages alphabetically, placing "contributing" last to match existing navigation.
  overviewPages.sort((a, b) => {
    if (a.link === "contributing") return 1;
    if (b.link === "contributing") return -1;
    return a.link.localeCompare(b.link);
  });
  siteStructure.overview.pages = overviewPages;

  toolingPages.sort((a, b) => a.label.localeCompare(b.label));
  siteStructure.tooling.pages = toolingPages;

  if (linterRules.length > 0) {
    siteStructure.tooling.linterRules = linterRules.sort((a, b) =>
      a.localeCompare(b),
    );
  }
  if (openAPILinterRules.length > 0) {
    siteStructure.tooling.openAPILinterRules = openAPILinterRules.sort((a, b) =>
      a.localeCompare(b),
    );
  }

  for (const [editionName, bucket] of editionsMap) {
    const categories = Array.from(bucket.categories.values())
      .sort((a, b) => a.categoryOrder - b.categoryOrder)
      .map((cat) => ({
        code: cat.code,
        title: cat.title,
        aeps: cat.aeps.sort((a, b) => Number(a.id) - Number(b.id)),
      }));

    siteStructure.aeps.editions[editionName] = {
      name: bucket.name,
      folder: bucket.folder,
      categories,
    };
  }

  return siteStructure;
}

/**
 * Get the latest edition name from a site structure.
 */
export function getLatestEditionName(
  siteStructure: SiteStructure,
): string | null {
  const editionNames = Object.keys(siteStructure.aeps.editions);
  if (editionNames.length === 0) return null;

  const currentFolderEdition = editionNames.find((name) =>
    isLatestEdition(siteStructure.aeps.editions[name] as any),
  );
  if (currentFolderEdition) return currentFolderEdition;

  const standardEdition = editionNames.find((name) =>
    ["general", "main", "default"].includes(name.toLowerCase()),
  );
  if (standardEdition) return standardEdition;

  return editionNames[0];
}
