import { defineConfig, passthroughImageService } from "astro/config";
import starlight from "@astrojs/starlight";
import astroMermaid from "./src/plugins/astro-mermaid.js";
import astroAepTabs from "./src/plugins/astro-aep-tabs.js";
import remarkAep from "./src/plugins/remark-aep.ts";
import { loadAepRedirects } from "./src/content/sources.ts";
import starlightBlog from "starlight-blog";
import tailwindcss from "@tailwindcss/vite";

const redirects = loadAepRedirects();

// https://astro.build/config
export default defineConfig({
  site: "https://aep.dev",
  redirects,
  image: {
    service: passthroughImageService(),
  },

  markdown: {
    remarkPlugins: [remarkAep],
  },

  integrations: [
    astroMermaid(),
    astroAepTabs(),
    starlight({
      title: "AEP",
      logo: {
        src: "./src/assets/aep.svg",
      },
      customCss: ["./src/styles/global.css"],
      // Sidebar navigation is rendered directly from the docs collection by
      // src/components/overrides/Sidebar.astro.
      sidebar: [],
      plugins: [starlightBlog({ navigation: "none" })],
      social: [
        {
          icon: "github",
          label: "GitHub",
          href: "https://github.com/aep-dev/aeps",
        },
        {
          icon: "blueSky",
          label: "BlueSky",
          href: "https://bsky.app/profile/aep.dev",
        },
        {
          icon: "youtube",
          label: "YouTube",
          href: "https://youtube.com/@aepdev/videos",
        },
      ],
      components: {
        Banner: "./src/components/overrides/Banner.astro",
        Head: "./src/components/overrides/Head.astro",
        Sidebar: "./src/components/overrides/Sidebar.astro",
        SkipLink: "./src/components/overrides/SkipLink.astro",
        TableOfContents: "./src/components/overrides/TableOfContents.astro",
        ThemeSelect: "./src/components/overrides/ThemeSelect.astro",
      },
    }),
  ],

  vite: {
    plugins: [tailwindcss()],
  },
});
