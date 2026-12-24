/**
 * RepertorioShell — sidebar and account controller shared by all signed-in pages.
 *
 * Handles the collapse toggle and mobile drawer everywhere (including /admin).
 * On public pages it also loads the session once and fills in the band
 * switcher, invite button, admin link, and account summary. Page scripts reuse
 * that session through RepertorioShell.ready instead of fetching it again.
 */
(function (global, document) {
  "use strict";

  const COLLAPSED_KEY = "repertorio.sidebar.collapsed";
  const MOBILE = global.matchMedia("(max-width: 760px)");

  const shell = document.querySelector("[data-app-shell]");
  const backdrop = document.querySelector("[data-sidebar-backdrop]");
  const toggle = document.querySelector("[data-sidebar-toggle]");
  const closeBtn = document.querySelector("[data-sidebar-close]");

  function t(key) {
    return global.RepertorioI18n.t(key);
  }

  function syncToggle() {
    const open = MOBILE.matches
      ? shell.classList.contains("is-mobile-open")
      : !shell.classList.contains("is-collapsed");
    toggle.setAttribute("aria-expanded", String(open));
  }

  function setDrawer(open) {
    shell.classList.toggle("is-mobile-open", open);
    backdrop.hidden = !open;
    syncToggle();
  }

  function closeDrawer() {
    if (!shell.classList.contains("is-mobile-open")) return;
    setDrawer(false);
    toggle.focus();
  }

  try {
    shell.classList.toggle("is-collapsed", global.localStorage.getItem(COLLAPSED_KEY) === "1");
  } catch (_err) {
    // Storage may be blocked; the sidebar simply starts expanded.
  }

  toggle.addEventListener("click", function () {
    if (MOBILE.matches) {
      const opening = !shell.classList.contains("is-mobile-open");
      setDrawer(opening);
      if (opening) closeBtn.focus();
      return;
    }
    const collapsed = shell.classList.toggle("is-collapsed");
    syncToggle();
    try {
      global.localStorage.setItem(COLLAPSED_KEY, collapsed ? "1" : "0");
    } catch (_err) {
      // Ignore storage restrictions.
    }
  });
  closeBtn.addEventListener("click", closeDrawer);
  backdrop.addEventListener("click", closeDrawer);
  document.addEventListener("keydown", function (ev) {
    if (ev.key === "Escape") closeDrawer();
  });
  MOBILE.addEventListener("change", function () {
    setDrawer(false);
  });
  syncToggle();

  // =========================================================================
  // Requests, toast, and invites (reused by band.js)
  // =========================================================================

  /**
   * Sends a JSON request, returning the body or throwing the server's message
   * with, in err.field, the form field it refers to.
   */
  async function api(method, url, body) {
    const opts = { method: method, headers: {} };
    if (body !== undefined) {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(body);
    }
    const res = await fetch(url, opts);
    if (res.status === 401) {
      global.location.href = "/login";
    }
    const data = await res.json().catch(function () { return null; });
    if (!res.ok) {
      const err = new Error((data && data.error) || t("band.request_failed"));
      err.field = (data && data.field) || "";
      throw err;
    }
    return data;
  }

  let toastTimer = null;
  function showToast(message, isError) {
    const el = document.getElementById("shell-toast");
    el.textContent = message;
    el.classList.toggle("is-error", Boolean(isError));
    el.hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { el.hidden = true; }, 5000);
  }

  function inviteURL(token) {
    return global.location.origin + "/signup/" + token;
  }

  /** Copies an invite link; when the clipboard is unavailable, shows the link. */
  async function copyInvite(token) {
    const url = inviteURL(token);
    try {
      await global.navigator.clipboard.writeText(url);
      showToast(t("invite.copied") + " " + url);
    } catch (_err) {
      showToast(url);
    }
  }

  /** Creates an invite for bandId, copies its link, and notifies the page. */
  async function createInvite(bandId) {
    const invite = await api("POST", "/api/bands/" + encodeURIComponent(bandId) + "/invites");
    await copyInvite(invite.token);
    global.dispatchEvent(new CustomEvent("repertorio:invite"));
  }

  // =========================================================================
  // Language saved on the account
  // =========================================================================

  let savedLocale = null; // Null until the account is known, "" if never chosen.
  let switchedEarly = false; // Language changed before the account was known.
  let saving = Promise.resolve();

  /**
   * Saves locale as the default language of the account. Requests run one at a
   * time, so after quick changes the last choice is the one that stays.
   *
   * @param {string} locale
   * @returns {Promise<void>} Rejects when the language could not be saved.
   */
  function saveLanguage(locale) {
    savedLocale = locale;
    const request = saving.then(function () {
      return api("PUT", "/api/account/language", { locale: locale });
    });
    saving = request.catch(function () {});
    return request;
  }

  function saveSwitchedLanguage(locale) {
    saveLanguage(locale).catch(function (err) { showToast(err.message, true); });
  }

  /**
   * Shows the page in the account's default language, which may have been chosen
   * on another device. A choice made while the page loaded wins over it.
   *
   * @param {{locale: (string|undefined)}} user The signed-in user.
   */
  function syncLanguage(user) {
    const I18n = global.RepertorioI18n;
    savedLocale = user.locale || "";
    if (switchedEarly) {
      if (I18n.getLocale() !== savedLocale) saveSwitchedLanguage(I18n.getLocale());
    } else if (savedLocale && savedLocale !== I18n.getLocale()) {
      I18n.setLocale(savedLocale);
    }
  }

  global.addEventListener("repertorio:lang", function (ev) {
    if (savedLocale === null) switchedEarly = true;
    else if (ev.detail !== savedLocale) saveSwitchedLanguage(ev.detail);
  });

  // =========================================================================
  // Session-dependent sidebar controls (public pages only)
  // =========================================================================

  function currentBand(me) {
    return (me.bands || []).find(function (b) { return b.id === me.currentBandId; }) || null;
  }

  function renderSession(me) {
    const band = currentBand(me);
    document.getElementById("shell-user-name").textContent = me.user.name;
    document.getElementById("shell-user-email").textContent = me.user.email;
    document.getElementById("shell-admin-link").hidden = !me.user.isAdmin;
    document.getElementById("shell-invite-btn").hidden = !band || band.role !== "owner";
    if (band) document.getElementById("shell-band-name").textContent = band.name;

    const select = document.getElementById("band-switcher");
    select.replaceChildren.apply(select, (me.bands || []).map(function (b) {
      return new Option(b.name, b.id, false, b.id === me.currentBandId);
    }));
    select.hidden = select.options.length < 2;
  }

  function bindSession(me) {
    const inviteBtn = document.getElementById("shell-invite-btn");
    inviteBtn.addEventListener("click", function () {
      inviteBtn.disabled = true;
      createInvite(me.currentBandId)
        .catch(function (err) { showToast(err.message, true); })
        .finally(function () { inviteBtn.disabled = false; });
    });

    document.getElementById("band-switcher").addEventListener("change", function (ev) {
      api("POST", "/api/auth/band", { bandId: ev.target.value })
        .then(function () {
          // A song belongs to one band, so its page makes no sense after switching.
          if (global.location.pathname.startsWith("/details/")) global.location.href = "/";
          else global.location.reload();
        })
        .catch(function (err) {
          ev.target.value = me.currentBandId;
          showToast(err.message, true);
        });
    });
  }

  /** Replaces the page with a "create your band" form for users without one. */
  function renderOnboarding() {
    const main = document.querySelector(".app-main > main");
    main.className = "page login-page";
    main.innerHTML =
      '<form class="sheet details-card signup-card" novalidate>' +
        '<div class="details-row"><div class="details-cell"><h1 class="signup-heading" data-i18n="band.create_title"></h1></div></div>' +
        '<div class="details-row"><div class="details-cell">' +
          '<input id="first-band-name" type="text" class="details-input" maxlength="120" data-i18n-placeholder="band.create_name" data-i18n-label="band.create_name"/>' +
        '</div></div>' +
        '<div class="details-row signup-row--footer"><div class="details-cell signup-cell--footer">' +
          '<p class="composer-feedback login-error" role="alert"></p>' +
          '<button type="submit" class="save-button login-submit" data-i18n="band.create_submit"></button>' +
        '</div></div>' +
      '</form>';
    global.RepertorioI18n.applyDOM();
    main.querySelector("form").addEventListener("submit", function (ev) {
      ev.preventDefault();
      api("POST", "/api/bands", { name: document.getElementById("first-band-name").value.trim() })
        .then(function () { global.location.reload(); })
        .catch(function (err) { main.querySelector(".login-error").textContent = err.message; });
    });
  }

  function loadSession() {
    return api("GET", "/api/auth/me").then(function (me) {
      syncLanguage(me.user);
      renderSession(me);
      bindSession(me);
      if (!me.bands || me.bands.length === 0) {
        // The account can be managed without a band, and a song page shows its own error.
        const path = global.location.pathname;
        if (path !== "/settings" && !path.startsWith("/details/")) renderOnboarding();
      }
      return me;
    });
  }

  // /admin renders its own account footer, so only public pages load the session.
  const logoutBtn = document.getElementById("shell-logout-btn");
  let ready = Promise.resolve(null);
  if (logoutBtn) {
    logoutBtn.addEventListener("click", function () {
      fetch("/api/auth/logout", { method: "POST" }).finally(function () {
        global.location.href = "/login";
      });
    });
    ready = loadSession();
    ready.catch(function (err) { showToast(err.message, true); });
  }

  // =========================================================================
  // Table cells on phones
  // =========================================================================

  /**
   * Copies the column names into the cells of table, because phones show each row
   * as a card without the header. It also marks cells that phones leave out for
   * being empty and those with several lines.
   */
  function labelCells(table) {
    const names = Array.from(table.tHead.rows[0].cells, function (th) { return th.textContent.trim(); });
    Array.from(table.tBodies[0].rows).forEach(function (row) {
      Array.from(row.cells).forEach(function (cell, i) {
        if (cell.colSpan > 1) return;
        cell.dataset.label = names[i];
        cell.classList.toggle("is-blank", cell.textContent.trim() === "—");
        cell.classList.toggle("is-stacked", cell.children.length > 1);
      });
    });
  }

  document.querySelectorAll(".data-table").forEach(function (table) {
    const label = function () { labelCells(table); };
    // Pages rebuild their rows whenever data or the language changes. Labels are
    // attributes, so setting them does not trigger this again.
    new MutationObserver(label).observe(table.tBodies[0], { childList: true });
    global.addEventListener("repertorio:lang", label);
    label();
  });

  /**
   * Builds a decorative Font Awesome icon, the script counterpart of the icon
   * helpers in internal/view/icons.templ.
   *
   * @param {string} classes Style and name, such as "fa-solid fa-plus".
   * @returns {HTMLElement}
   */
  function icon(classes) {
    const node = document.createElement("i");
    node.className = "icon " + classes;
    // Screen readers skip it: the control around it carries the label.
    node.setAttribute("aria-hidden", "true");
    return node;
  }

  global.RepertorioShell = {
    ready: ready,
    api: api,
    closeDrawer: closeDrawer,
    copyInvite: copyInvite,
    icon: icon,
    createInvite: createInvite,
    inviteURL: inviteURL,
    renderSession: renderSession,
    saveLanguage: saveLanguage,
    showToast: showToast,
    syncLanguage: syncLanguage
  };
})(window, document);
