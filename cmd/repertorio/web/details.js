/**
 * Song details page controller (docs/details.jpg & docs/google-drive-dropdown.jpg).
 * Loads and persists extended song metadata via GET /api/songs/{id} and
 * PUT /api/songs/{id}/details.
 */
(function (global, document) {
  "use strict";

  const params = new URLSearchParams(global.location.search);
  const songId = params.get("id");
  const StoreAPI = global.RepertorioStore;
  const t = global.RepertorioI18n.t;

  // Attachment categories are stored in Portuguese; these are their labels.
  const CATEGORY_KEYS = {
    "tab/partitura": "details.tab_sheet",
    "gravação": "details.recording",
    "ideias": "details.ideas"
  };

  const els = {
    form: document.getElementById("details-form"),
    name: document.getElementById("detail-name"),
    isCover: document.getElementById("detail-is-cover"),
    coverToggle: document.getElementById("cover-toggle"),
    coverWrap: document.getElementById("cover-artist-wrap"),
    coverArtist: document.getElementById("detail-cover-artist"),
    clearCoverBtn: document.getElementById("clear-cover-btn"),
    duration: document.getElementById("detail-duration"),
    bpm: document.getElementById("detail-bpm"),
    key: document.getElementById("detail-key"),
    keyList: document.getElementById("details-key-list"),
    tuning: document.getElementById("detail-tuning"),
    streaming: document.getElementById("detail-streaming"),
    streamingOpen: document.getElementById("streaming-open-link"),
    gdriveBtn: document.getElementById("gdrive-btn"),
    gdriveDropdown: document.getElementById("gdrive-dropdown"),
    lyrics: document.getElementById("detail-lyrics"),
    notes: document.getElementById("detail-notes"),
    attachmentsList: document.getElementById("attachments-list"),
    saveBtn: document.getElementById("save-details-btn"),
    saveStatus: document.getElementById("save-status")
  };

  let attachments = [];
  let prevDuration = "";
  let songName = "";
  let isLoaded = false;

  /** Fills the major/minor suggestions with names in the current language. */
  function renderKeyOptions() {
    els.keyList.replaceChildren.apply(els.keyList, StoreAPI.MUSICAL_KEYS.map(function (entry) {
      const opt = document.createElement("option");
      opt.value = entry.value;
      opt.label = entry.label;
      return opt;
    }));
  }

  /** Returns the translated name of a stored attachment category. */
  function categoryLabel(category) {
    if (!category) return t("details.file");
    const key = CATEGORY_KEYS[category];
    return key ? t(key) : category;
  }

  /** Shows the saved song name in the browser tab. */
  function updatePageTitle() {
    document.title = (songName || t("details.title")) + " — " + t("app.title");
  }

  function setStatus(text, isError) {
    els.saveStatus.textContent = text;
    els.saveStatus.style.color = isError ? "#D9414E" : "";
  }

  /**
   * Shows either the "Cover?" toggle or the original artist field, so both
   * states share a single row of the details card.
   */
  function syncCoverVisibility() {
    // The checkbox stays the source of truth for isCover even while hidden, so
    // a cover without a known artist can still be saved.
    els.coverToggle.hidden = els.isCover.checked;
    els.coverWrap.hidden = !els.isCover.checked;
  }

  function syncStreamingLink() {
    const url = els.streaming.value.trim();
    if (url && /^https?:\/\//i.test(url)) {
      els.streamingOpen.href = url;
      els.streamingOpen.hidden = false;
    } else {
      els.streamingOpen.hidden = true;
    }
  }

  function renderAttachments() {
    els.attachmentsList.textContent = "";
    if (!attachments.length) {
      const empty = document.createElement("li");
      empty.className = "attachments-empty";
      empty.textContent = t("details.attachments_empty");
      els.attachmentsList.appendChild(empty);
      return;
    }

    attachments.forEach(function (att, idx) {
      const li = document.createElement("li");
      li.className = "attachment-item";

      const badge = document.createElement("span");
      badge.className = "attachment-badge";
      badge.textContent = categoryLabel(att.category);

      const link = document.createElement("a");
      link.className = "attachment-link";
      link.textContent = att.name || att.url;
      link.href = att.url || "#";
      link.target = "_blank";
      link.rel = "noopener noreferrer";

      const del = document.createElement("button");
      del.type = "button";
      del.className = "delete-button";
      del.title = t("details.remove_attachment");
      del.setAttribute("aria-label", del.title + ": " + link.textContent);
      del.appendChild(global.RepertorioShell.icon("fa-solid fa-xmark"));
      del.addEventListener("click", function () {
        attachments.splice(idx, 1);
        renderAttachments();
        saveDetails();
      });

      li.appendChild(badge);
      li.appendChild(link);
      li.appendChild(del);
      els.attachmentsList.appendChild(li);
    });
  }

  function loadDetails() {
    if (!songId) {
      setStatus(t("details.no_song"), true);
      return;
    }
    fetch("/api/songs/" + encodeURIComponent(songId))
      .then(function (res) {
        if (res.status === 401) {
          global.location.href = "/login";
          return null;
        }
        if (!res.ok) throw new Error("not found");
        return res.json();
      })
      .then(function (d) {
        if (!d) return;
        els.name.value = d.name || "";
        els.isCover.checked = Boolean(d.isCover);
        els.coverArtist.value = d.coverArtist || "";
        els.duration.value = d.duration || "";
        prevDuration = els.duration.value;
        els.bpm.value = d.bpm || "";
        els.key.value = d.key || "";
        els.tuning.value = d.tuning || "";
        els.streaming.value = d.streamingUrl || "";
        els.lyrics.value = d.lyrics || "";
        els.notes.value = d.notes || "";
        attachments = Array.isArray(d.attachments) ? d.attachments : [];
        syncCoverVisibility();
        syncStreamingLink();
        renderAttachments();
        songName = d.name || "";
        isLoaded = true;
        updatePageTitle();
      })
      .catch(function () {
        setStatus(t("details.load_failed"), true);
      });
  }

  function saveDetails() {
    if (!songId) return;
    setStatus(t("details.saving"));

    // The server only knows Portuguese key names, so "D minor" is sent as "Dm".
    const key = StoreAPI.normalizeKey(els.key.value);
    const payload = {
      id: songId,
      name: els.name.value,
      duration: els.duration.value,
      key: key.ok ? key.value : els.key.value,
      isCover: els.isCover.checked,
      coverArtist: els.isCover.checked ? els.coverArtist.value : "",
      bpm: els.bpm.value,
      tuning: els.tuning.value,
      streamingUrl: els.streaming.value,
      lyrics: els.lyrics.value,
      notes: els.notes.value,
      attachments: attachments
    };

    fetch("/api/songs/" + encodeURIComponent(songId) + "/details", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload)
    })
      .then(function (res) {
        return res.json().then(function (body) {
          if (!res.ok) throw new Error(body.error || t("details.save_failed"));
          return body;
        });
      })
      .then(function (saved) {
        els.duration.value = saved.duration || "";
        prevDuration = els.duration.value;
        els.key.value = saved.key || "";
        songName = saved.name || "";
        updatePageTitle();
        setStatus(t("details.saved"));
      })
      .catch(function (err) {
        setStatus(err.message, true);
      });
  }

  // MM:SS mask on duration field.
  els.duration.addEventListener("input", function () {
    const masked = StoreAPI.maskDurationInput(els.duration.value, prevDuration);
    if (masked !== els.duration.value) els.duration.value = masked;
    prevDuration = els.duration.value;
  });

  els.isCover.addEventListener("change", function () {
    syncCoverVisibility();
    if (els.isCover.checked) els.coverArtist.focus();
  });

  els.clearCoverBtn.addEventListener("click", function () {
    els.coverArtist.value = "";
    els.isCover.checked = false;
    syncCoverVisibility();
    // The clicked button is now hidden; keep keyboard focus in the same cell.
    els.isCover.focus();
  });

  els.streaming.addEventListener("input", syncStreamingLink);

  // GDRIVE dropdown toggle and menu items.
  els.gdriveBtn.addEventListener("click", function (event) {
    event.stopPropagation();
    const open = !els.gdriveDropdown.hidden;
    els.gdriveDropdown.hidden = open;
    els.gdriveBtn.setAttribute("aria-expanded", String(!open));
  });

  els.gdriveDropdown.addEventListener("click", function (event) {
    const item = event.target.closest(".gdrive-item");
    if (!item) return;
    const category = item.dataset.category;
    els.gdriveDropdown.hidden = true;
    els.gdriveBtn.setAttribute("aria-expanded", "false");

    const name = global.prompt(t("details.prompt_name", { category: categoryLabel(category) }));
    if (!name) return;
    const url = global.prompt(t("details.prompt_url"), "https://drive.google.com/");
    if (url === null) return;

    attachments.push({
      id: "att-" + Date.now(),
      category: category,
      name: name.trim(),
      url: url.trim()
    });
    renderAttachments();
    saveDetails();
  });

  document.addEventListener("click", function () {
    els.gdriveDropdown.hidden = true;
    els.gdriveBtn.setAttribute("aria-expanded", "false");
  });

  els.saveBtn.addEventListener("click", saveDetails);
  els.form.addEventListener("submit", function (event) {
    event.preventDefault();
    saveDetails();
  });

  global.addEventListener("repertorio:lang", function () {
    renderKeyOptions();
    // Before the song arrives there is nothing to redraw.
    if (!isLoaded) return;
    renderAttachments();
    updatePageTitle();
  });

  renderKeyOptions();
  loadDetails();
})(window, document);
