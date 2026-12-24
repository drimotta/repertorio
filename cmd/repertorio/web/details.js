/**
 * Song details page controller (docs/details.jpg & docs/google-drive-dropdown.jpg).
 * Loads and persists extended song metadata via GET /api/songs/{id} and
 * PUT /api/songs/{id}/details. The song's links are handled by links.js, and
 * uploads to Google Drive by drive.js.
 */
(function (global, document) {
  "use strict";

  const songId = document.getElementById("details-form").dataset.songId;
  const StoreAPI = global.RepertorioStore;
  const t = global.RepertorioI18n.t;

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
    player: document.getElementById("streaming-player"),
    removeStreamingBtn: document.getElementById("remove-streaming-btn"),
    lyrics: document.getElementById("detail-lyrics"),
    notes: document.getElementById("detail-notes"),
    saveBtn: document.getElementById("save-details-btn"),
    saveStatus: document.getElementById("save-status")
  };

  let prevDuration = "";
  let songName = "";
  let isLoaded = false;
  let isDirty = false; // Whether the form has edits that were not saved.

  /** Fills the major/minor suggestions with names in the current language. */
  function renderKeyOptions() {
    els.keyList.replaceChildren.apply(els.keyList, StoreAPI.MUSICAL_KEYS.map(function (entry) {
      const opt = document.createElement("option");
      opt.value = entry.value;
      opt.label = entry.label;
      return opt;
    }));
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

  /** Names the player for screen readers in the current language. */
  function updatePlayerTitle() {
    const frame = els.player.querySelector("iframe");
    if (frame) frame.title = t("details.player_title", { service: frame.dataset.service });
  }

  /**
   * Shows the player of the saved streaming link in place of its input, or the
   * input when there is no player.
   * @param {?{service: string, url: string, height: number}} player Sent by the
   *   server, which only builds addresses of services it knows.
   */
  function showPlayer(player) {
    els.streaming.hidden = Boolean(player);
    els.player.hidden = !player;
    els.removeStreamingBtn.hidden = !player;
    if (!player) {
      els.player.replaceChildren(); // Also stops the music.
      return;
    }
    const current = els.player.querySelector("iframe");
    // Saving other fields must not interrupt a song that is playing.
    if (current && current.src === player.url) return;

    const frame = document.createElement("iframe");
    frame.className = "streaming-frame";
    frame.dataset.service = player.service;
    frame.height = player.height;
    frame.allow = "autoplay; encrypted-media; fullscreen; picture-in-picture";
    // The site's own policy hides the referrer, which YouTube needs to play.
    frame.referrerPolicy = "strict-origin-when-cross-origin";
    frame.src = player.url;
    els.player.replaceChildren(frame);
    updatePlayerTitle();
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
        syncCoverVisibility();
        syncStreamingLink();
        showPlayer(d.streamingPlayer);
        songName = d.name || "";
        isLoaded = true;
        updatePageTitle();
      })
      .catch(function () {
        setStatus(t("details.load_failed"), true);
      });
  }

  /** Saves the form; the promise tells whether it worked. */
  function saveDetails() {
    if (!songId) return Promise.resolve(false);
    isDirty = false; // Edits made while the request runs count as new.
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
      notes: els.notes.value
    };

    return fetch("/api/songs/" + encodeURIComponent(songId) + "/details", {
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
        // The link may have been edited again while the request ran.
        if (els.streaming.value === payload.streamingUrl) showPlayer(saved.streamingPlayer);
        songName = saved.name || "";
        updatePageTitle();
        setStatus(t("details.saved"));
        return true;
      })
      .catch(function (err) {
        isDirty = true;
        setStatus(err.message, true);
        return false;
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

  // Like clearing the cover artist, this only takes effect once saved.
  els.removeStreamingBtn.addEventListener("click", function () {
    els.streaming.value = "";
    isDirty = true;
    showPlayer(null);
    syncStreamingLink();
    // The clicked button is now hidden; keep keyboard focus in the same cell.
    els.streaming.focus();
  });

  els.form.addEventListener("input", function () { isDirty = true; });
  els.clearCoverBtn.addEventListener("click", function () { isDirty = true; });
  els.saveBtn.addEventListener("click", saveDetails);
  els.form.addEventListener("submit", function (event) {
    event.preventDefault();
    saveDetails();
  });

  global.addEventListener("repertorio:lang", function () {
    renderKeyOptions();
    // Before the song arrives there is nothing to redraw.
    if (!isLoaded) return;
    updatePageTitle();
    updatePlayerTitle();
  });

  global.RepertorioDetails = {
    /**
     * Saves pending edits before leaving the page. Resolves to false when they
     * could not be saved, in which case the caller should stay.
     */
    savePending: function () {
      // Saving an unloaded form would overwrite the song with blanks.
      return isLoaded && isDirty ? saveDetails() : Promise.resolve(true);
    }
  };

  renderKeyOptions();
  loadDetails();
})(window, document);
