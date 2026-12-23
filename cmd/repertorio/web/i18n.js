/**
 * RepertorioI18n — Lightweight client-side i18n catalog and DOM translator
 * supporting Brazilian Portuguese (pt-BR, default), English (en), and Spanish (es).
 */
(function (global, document) {
  "use strict";

  const STORAGE_KEY = "repertorio.lang";
  const SUPPORTED = ["pt-BR", "en", "es"];

  const CATALOG = {
    "pt-BR": {
      "app.title": "Repertório",
      "composer.add_prompt": "Adicionar música...",
      "composer.name_placeholder": "Nome da música...",
      "composer.key_placeholder": "Tom",
      "table.name": "Nome",
      "table.duration": "Duração",
      "table.key": "Tom",
      "footer.hint": "Clique em um campo para editar · Arraste para reordenar",
      "footer.reset": "Restaurar exemplo",
      "toast.undo": "Desfazer",
      "login.title": "Entrar",
      "login.email": "E-mail",
      "login.password": "Senha",
      "login.submit": "Entrar",
      "details.title": "Detalhes",
      "details.back": "← Repertório",
      "details.save": "Salvar",
      "details.cover": "Cover?",
      "details.lyrics": "Letra",
      "details.notes": "Anotações",
      "details.attachments": "Links e arquivos",
      "details.tab_sheet": "tab/partitura",
      "details.recording": "gravação",
      "details.ideas": "ideias"
    },
    en: {
      "app.title": "Repertoire",
      "composer.add_prompt": "Add song...",
      "composer.name_placeholder": "Song name...",
      "composer.key_placeholder": "Key",
      "table.name": "Name",
      "table.duration": "Length",
      "table.key": "Key",
      "footer.hint": "Click any field to edit · Drag to reorder",
      "footer.reset": "Restore example",
      "toast.undo": "Undo",
      "login.title": "Sign in",
      "login.email": "Email",
      "login.password": "Password",
      "login.submit": "Sign in",
      "details.title": "Details",
      "details.back": "← Repertoire",
      "details.save": "Save",
      "details.cover": "Cover?",
      "details.lyrics": "Lyrics",
      "details.notes": "Notes",
      "details.attachments": "Links & files",
      "details.tab_sheet": "tab/sheet",
      "details.recording": "recording",
      "details.ideas": "ideas"
    },
    es: {
      "app.title": "Repertorio",
      "composer.add_prompt": "Añadir canción...",
      "composer.name_placeholder": "Nombre de la canción...",
      "composer.key_placeholder": "Tono",
      "table.name": "Nombre",
      "table.duration": "Duración",
      "table.key": "Tono",
      "footer.hint": "Haz clic en un campo para editar · Arrastra para reordenar",
      "footer.reset": "Restaurar ejemplo",
      "toast.undo": "Deshacer",
      "login.title": "Iniciar sesión",
      "login.email": "Correo",
      "login.password": "Contraseña",
      "login.submit": "Entrar",
      "details.title": "Detalles",
      "details.back": "← Repertorio",
      "details.save": "Guardar",
      "details.cover": "¿Cover?",
      "details.lyrics": "Letra",
      "details.notes": "Notas",
      "details.attachments": "Enlaces y archivos",
      "details.tab_sheet": "tab/partitura",
      "details.recording": "grabación",
      "details.ideas": "ideas"
    }
  };

  function resolveLocale(raw) {
    const tag = String(raw || "").toLowerCase();
    if (tag.startsWith("en")) return "en";
    if (tag.startsWith("es")) return "es";
    return "pt-BR";
  }

  let currentLocale = "pt-BR";
  try {
    const saved = global.localStorage.getItem(STORAGE_KEY);
    currentLocale = saved ? resolveLocale(saved) : resolveLocale(global.navigator.language);
  } catch (_err) {
    currentLocale = "pt-BR";
  }

  function t(key) {
    const table = CATALOG[currentLocale] || CATALOG["pt-BR"];
    return table[key] || CATALOG["pt-BR"][key] || key;
  }

  function applyDOM() {
    document.documentElement.lang = currentLocale;
    document.querySelectorAll("[data-i18n]").forEach(function (el) {
      el.textContent = t(el.dataset.i18n);
    });
    document.querySelectorAll("[data-i18n-placeholder]").forEach(function (el) {
      el.placeholder = t(el.dataset.i18nPlaceholder);
    });
    document.querySelectorAll("[data-lang-btn]").forEach(function (btn) {
      const active = btn.dataset.langBtn === currentLocale;
      btn.setAttribute("aria-pressed", String(active));
      btn.style.fontWeight = active ? "700" : "400";
      btn.style.color = active ? "var(--sky-vivid)" : "var(--ink-muted)";
    });
  }

  function setLocale(next) {
    if (!SUPPORTED.includes(next)) next = "pt-BR";
    currentLocale = next;
    try {
      global.localStorage.setItem(STORAGE_KEY, next);
    } catch (_err) {
      // Ignore storage restrictions.
    }
    // Mirror the selected locale into a cookie so server-rendered templ pages
    // localize immediately on subsequent navigations.
    document.cookie = "repertorio_lang=" + encodeURIComponent(next) + "; path=/; SameSite=Lax";
    applyDOM();
    global.dispatchEvent(new CustomEvent("repertorio:lang", { detail: next }));
  }

  function mountSwitcher() {
    const bar = document.createElement("nav");
    bar.setAttribute("aria-label", "Language");
    bar.style.cssText =
      "display:flex;justify-content:flex-end;gap:10px;max-width:780px;margin:0 auto;padding:12px 24px 0;font-size:0.78rem;";

    [
      { code: "pt-BR", label: "PT" },
      { code: "en", label: "EN" },
      { code: "es", label: "ES" }
    ].forEach(function (item) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.dataset.langBtn = item.code;
      btn.textContent = item.label;
      btn.style.cssText =
        "border:0;background:transparent;cursor:pointer;font-family:var(--font-body);padding:2px 4px;";
      btn.addEventListener("click", function () {
        setLocale(item.code);
      });
      bar.appendChild(btn);
    });

    document.body.prepend(bar);
    applyDOM();
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", mountSwitcher);
  } else {
    mountSwitcher();
  }

  global.RepertorioI18n = {
    t: t,
    setLocale: setLocale,
    getLocale: function () { return currentLocale; },
    applyDOM: applyDOM
  };
})(window, document);
