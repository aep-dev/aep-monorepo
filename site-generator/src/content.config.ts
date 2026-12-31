import { defineCollection, z } from "astro:content";
import { docsSchema } from "@astrojs/starlight/schema";
import { blogSchema } from "starlight-blog/schema";
import { aepDocsLoader } from "./content/loader";

export const collections = {
  docs: defineCollection({
    loader: aepDocsLoader(),
    schema: docsSchema({
      extend: (context) => {
        return blogSchema(context).extend({
          isAEP: z.optional(z.boolean()),
          created: z.optional(z.date()),
          updated: z.optional(z.date()),
          id: z.optional(z.number()),
          aepId: z.optional(z.string()),
          aepSlug: z.optional(z.string()),
          edition: z.optional(z.string()),
          editionFolder: z.optional(z.string()),
          category: z.optional(z.string()),
          categoryTitle: z.optional(z.string()),
          categoryOrder: z.optional(z.number()),
          order: z.optional(z.number()),
          state: z.optional(z.string()),
          section: z.optional(z.string()),
          sidebarLabel: z.optional(z.string()),
          ruleAep: z.optional(z.string()),
        });
      },
    }),
  }),
};
