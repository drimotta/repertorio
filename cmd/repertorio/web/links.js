/**
 * RepertorioLinks — the "Links & files" pane of the song details page. Lists the
 * song's links by category, removes them, and adds pasted URLs through a dialog.
 * drive.js adds the links of uploaded files with RepertorioLinks.add().
 */
(function (global, document) {
  "use strict";

  const Shell = global.RepertorioShell;
  const UI = global.RepertorioUI;
  const t = global.RepertorioI18n.t;

  const songId = new URLSearchParams(global.location.search).get("id");
  const baseURL = "/api/songs/" + encodeURIComponent(songId || "") + "/links";

  // Labels by category, in display order.
  const CATEGORIES = {
    recordings: "link.category_recordings",
    tabs: "link.category_tabs",
    ideas: "link.category_ideas",
    others: "link.category_others"
  };

  const list = document.getElementById("links-list");
  const addBtn = document.getElementById("add-link-btn");
  const url = document.getElementById("link-url");
  const name = document.getElementById("link-name");
  const category = document.getElementById("link-category");

  let links = null; // Null until loaded.
  let loadFailed = false;

  /** Builds a link's name, clickable only when its URL is a web address. */
  function linkName(link) {
    // Links from older versions may lack a URL or hold anything in it, and a
    // "javascript:" address would run in the reader's session.
    if (!/^https?:\/\//i.test(link.url)) return UI.el("span", "link-name", link.name || link.url);
    const anchor = UI.el("a", "link-name", link.name || link.url);
    anchor.href = link.url;
    anchor.target = "_blank";
    anchor.rel = "noopener noreferrer";
    return anchor;
  }

  function linkItem(link) {
    const item = UI.el("li", "link-item");
    if (link.driveFileId) item.appendChild(Shell.icon("fa-brands fa-google-drive"));
    item.appendChild(linkName(link));

    const del = UI.button("", "delete-button", function () { remove(link, del); });
    del.title = t("link.remove");
    del.setAttribute("aria-label", del.title + ": " + (link.name || link.url));
    del.appendChild(Shell.icon("fa-solid fa-xmark"));
    item.appendChild(del);
    return item;
  }

  function render() {
    if (loadFailed || !links || !links.length) {
      const message = loadFailed ? t("link.load_failed") : t("link.empty");
      list.replaceChildren(loadFailed || links ? UI.el("p", "links-empty", message) : "");
      return;
    }
    const groups = Object.keys(CATEGORIES).map(function (key) {
      const members = links.filter(function (link) { return link.category === key; });
      if (!members.length) return null;
      const group = UI.el("section");
      const items = UI.el("ul", "links-group-items");
      items.append.apply(items, members.map(linkItem));
      group.append(UI.el("h3", "links-group-title", t(CATEGORIES[key])), items);
      return group;
    });
    list.replaceChildren.apply(list, groups.filter(Boolean));
  }

  /** Shows a link that was just created. */
  function add(link) {
    // A retried upload can return a link that is already listed.
    links = (links || []).filter(function (other) { return other.id !== link.id; }).concat(link);
    render();
  }

  function remove(link, button) {
    button.disabled = true;
    Shell.api("DELETE", baseURL + "/" + encodeURIComponent(link.id))
      .then(function () {
        links = links.filter(function (other) { return other.id !== link.id; });
        render();
        // The removed button had the focus; keep keyboard users in this pane.
        addBtn.focus();
        Shell.showToast(link.driveFileId ? t("link.removed_drive") : t("link.removed"));
      })
      .catch(function (err) {
        button.disabled = false;
        Shell.showToast(err.message, true);
      });
  }

  addBtn.addEventListener("click", function () {
    url.value = "";
    name.value = "";
    UI.openModal("modal-link", url);
  });

  UI.bindForm("modal-link", "link.added", function () {
    return Shell.api("POST", baseURL, { category: category.value, name: name.value, url: url.value }).then(add);
  }, function () {});

  global.addEventListener("repertorio:lang", render);

  if (songId) {
    Shell.api("GET", baseURL)
      .then(function (body) { links = body.links; })
      .catch(function () { loadFailed = true; })
      .then(render);
  } else {
    // details.js reports the missing song.
    addBtn.disabled = true;
  }

  global.RepertorioLinks = { add: add };
})(window, document);
