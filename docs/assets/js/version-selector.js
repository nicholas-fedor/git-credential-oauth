// Fills the navbar version selector from versions.json in mike's format. versions.json and every
// version live one level above this build's root, at ../versions.json and ../<version>/. The URLs are
// resolved against the page, so the selector works on any host that serves the site. A publish
// changes versions.json and the sitemaps, so a cached copy is checked with the host before use.
(function () {
  const selector = document.querySelector(".version-selector");
  if (!selector) return;

  const label = selector.querySelector(".version-label");
  const menu = selector.querySelector(".hextra-language-options");
  const check = selector.querySelector(".version-check");
  const current = selector.dataset.version;
  const base = new URL(selector.dataset.base, window.location.href);

  // Counts the selections, so a slow lookup can't override a later one.
  let selections = 0;

  // Returns the current page in the target version when its sitemap lists that page, and the target's
  // root otherwise. Sitemap entries carry the site's own host, which differs from a preview's host,
  // so only their paths are compared.
  const correspondingPage = async (target) => {
    const { pathname, search, hash } = window.location;
    const page = new URL(pathname.slice(base.pathname.length), target);

    try {
      const response = await fetch(new URL("sitemap.xml", target), { cache: "no-cache" });
      if (!response.ok) return target;
      const xml = new DOMParser().parseFromString(await response.text(), "application/xml");
      const listed = Array.from(xml.querySelectorAll("loc")).some(
        (loc) => new URL(loc.textContent.trim()).pathname === page.pathname,
      );
      if (!listed) return target;

      page.search = search;
      page.hash = hash;
      return page;
    } catch {
      return target;
    }
  };

  const render = (versions) => {
    for (const { version, title, aliases } of versions) {
      const target = new URL(`../${version}/`, base);

      const link = document.createElement("a");
      link.href = target.href;
      link.setAttribute("role", "menuitem");
      link.className =
        "hx:text-gray-700 hx:dark:text-gray-300 hx:hover:bg-gray-100 hx:hover:text-gray-900 hx:dark:hover:bg-neutral-800 hx:dark:hover:text-gray-100 hx:relative hx:cursor-pointer hx:whitespace-nowrap hx:rounded-sm hx:py-1.5 hx:transition-colors hx:ltr:pl-3 hx:ltr:pr-9 hx:rtl:pr-3 hx:rtl:pl-9";
      link.textContent = title;

      for (const alias of aliases) {
        const badge = document.createElement("span");
        badge.className = "version-alias";
        badge.textContent = alias;
        link.append(badge);
      }

      if (version === current) {
        link.setAttribute("aria-current", "true");
        link.append(check.content.cloneNode(true));
        label.textContent = title;
      }

      // Modified clicks keep the browser's default, such as opening the version root in a new tab.
      link.addEventListener("click", async (event) => {
        if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
        event.preventDefault();
        const selection = ++selections;
        const page = await correspondingPage(target);
        if (selection === selections) window.location.assign(page);
      });

      const item = document.createElement("li");
      item.setAttribute("role", "none");
      item.className = "hx:flex hx:flex-col";
      item.append(link);
      menu.append(item);
    }
  };

  fetch(new URL("../versions.json", base), { cache: "no-cache" })
    .then((response) => {
      if (!response.ok) throw new Error(`versions.json: HTTP ${response.status}`);
      return response.json();
    })
    .then(render)
    .catch((error) => {
      console.warn("Version selector disabled:", error);
      selector.classList.add("hx:hidden");
    });
})();
