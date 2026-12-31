/**
 * Lightweight Astro integration that registers Starlight's `<starlight-tabs>`
 * and `<starlight-tabs-restore>` custom elements globally so Markdown-rendered
 * tab panels work without MDX imports.
 */
export default function astroAepTabs() {
  return {
    name: "astro-aep-tabs",
    hooks: {
      "astro:config:setup"({ injectScript }) {
        injectScript(
          "page",
          `
if (!customElements.get("starlight-tabs-restore")) {
  class StarlightTabsRestore extends HTMLElement {
    connectedCallback() {
      const starlightTabs = this.closest("starlight-tabs");
      if (!(starlightTabs instanceof HTMLElement) || typeof localStorage === "undefined") return;
      const syncKey = starlightTabs.dataset.syncKey;
      if (!syncKey) return;
      const label = localStorage.getItem(\`starlight-synced-tabs__\${syncKey}\`);
      if (!label) return;
      const tabs = [...starlightTabs.querySelectorAll('[role="tab"]')];
      const tabIndexToRestore = tabs.findIndex(
        (tab) => tab instanceof HTMLAnchorElement && tab.textContent?.trim() === label,
      );
      const panels = starlightTabs.querySelectorAll(':scope > [role="tabpanel"]');
      const newTab = tabs[tabIndexToRestore];
      const newPanel = panels[tabIndexToRestore];
      if (tabIndexToRestore < 1 || !newTab || !newPanel) return;
      tabs[0]?.setAttribute("aria-selected", "false");
      tabs[0]?.setAttribute("tabindex", "-1");
      panels?.[0]?.setAttribute("hidden", "true");
      newTab.removeAttribute("tabindex");
      newTab.setAttribute("aria-selected", "true");
      newPanel.removeAttribute("hidden");
    }
  }
  customElements.define("starlight-tabs-restore", StarlightTabsRestore);
}

if (!customElements.get("starlight-tabs")) {
  class StarlightTabs extends HTMLElement {
    static #syncedTabs = new Map();
    #syncKey;
    #storageKeyPrefix = "starlight-synced-tabs__";

    constructor() {
      super();
      const tablist = this.querySelector('[role="tablist"]');
      if (!tablist) return;
      this.tabs = [...tablist.querySelectorAll('[role="tab"]')];
      this.panels = [...this.querySelectorAll(':scope > [role="tabpanel"]')];
      this.#syncKey = this.dataset.syncKey;

      if (this.#syncKey) {
        const syncedTabs = StarlightTabs.#syncedTabs.get(this.#syncKey) ?? [];
        syncedTabs.push(this);
        StarlightTabs.#syncedTabs.set(this.#syncKey, syncedTabs);
      }

      this.tabs.forEach((tab, i) => {
        tab.addEventListener("click", (e) => {
          e.preventDefault();
          const currentTab = tablist.querySelector('[aria-selected="true"]');
          if (e.currentTarget !== currentTab) {
            this.switchTab(e.currentTarget, i);
          }
        });

        tab.addEventListener("keydown", (e) => {
          const index = this.tabs.indexOf(e.currentTarget);
          const nextIndex =
            e.key === "ArrowLeft"
              ? index - 1
              : e.key === "ArrowRight"
                ? index + 1
                : e.key === "Home"
                  ? 0
                  : e.key === "End"
                    ? this.tabs.length - 1
                    : null;
          if (nextIndex !== null && this.tabs[nextIndex]) {
            e.preventDefault();
            this.switchTab(this.tabs[nextIndex], nextIndex);
          }
        });
      });
    }

    switchTab(newTab, index, shouldSync = true) {
      if (!newTab) return;
      const previousTabsOffset = shouldSync ? this.getBoundingClientRect().top : 0;

      this.tabs.forEach((tab) => {
        tab.setAttribute("aria-selected", "false");
        tab.setAttribute("tabindex", "-1");
      });
      this.panels.forEach((panel) => {
        panel.hidden = true;
      });

      const newPanel = this.panels[index];
      if (newPanel) newPanel.hidden = false;
      newTab.removeAttribute("tabindex");
      newTab.setAttribute("aria-selected", "true");

      if (shouldSync) {
        newTab.focus();
        StarlightTabs.#syncTabs(this, newTab);
        window.scrollTo({
          top: window.scrollY + (this.getBoundingClientRect().top - previousTabsOffset),
          behavior: "instant",
        });
      }
    }

    #persistSyncedTabs(label) {
      if (!this.#syncKey || typeof localStorage === "undefined") return;
      localStorage.setItem(this.#storageKeyPrefix + this.#syncKey, label);
    }

    static #syncTabs(emitter, newTab) {
      const syncKey = emitter.#syncKey;
      const label = newTab.textContent?.trim();
      if (!syncKey || !label) return;
      const syncedTabs = StarlightTabs.#syncedTabs.get(syncKey);
      if (!syncedTabs) return;

      for (const receiver of syncedTabs) {
        if (receiver === emitter) continue;
        const labelIndex = receiver.tabs.findIndex(
          (tab) => tab.textContent?.trim() === label,
        );
        if (labelIndex === -1) continue;
        receiver.switchTab(receiver.tabs[labelIndex], labelIndex, false);
      }

      emitter.#persistSyncedTabs(label);
    }
  }
  customElements.define("starlight-tabs", StarlightTabs);
}
`,
        );
      },
    },
  };
}
