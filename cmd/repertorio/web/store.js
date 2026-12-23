/**
 * RepertorioStore (Go + SQLite API adapter).
 *
 * Keeps the exact interface expected by app.js while persisting all CRUD,
 * reordering, undo-restore, and reset actions to the Go backend (/api/songs).
 */
(function (global) {
  "use strict";

  const MUSICAL_KEYS = [
    { value: "C", label: "Dó maior", group: "Maiores" },
    { value: "C#", label: "Dó# maior", group: "Maiores" },
    { value: "Db", label: "Ré♭ maior", group: "Maiores" },
    { value: "D", label: "Ré maior", group: "Maiores" },
    { value: "D#", label: "Ré# maior", group: "Maiores" },
    { value: "Eb", label: "Mi♭ maior", group: "Maiores" },
    { value: "E", label: "Mi maior", group: "Maiores" },
    { value: "F", label: "Fá maior", group: "Maiores" },
    { value: "F#", label: "Fá# maior", group: "Maiores" },
    { value: "Gb", label: "Sol♭ maior", group: "Maiores" },
    { value: "G", label: "Sol maior", group: "Maiores" },
    { value: "G#", label: "Sol# maior", group: "Maiores" },
    { value: "Ab", label: "Lá♭ maior", group: "Maiores" },
    { value: "A", label: "Lá maior", group: "Maiores" },
    { value: "A#", label: "Lá# maior", group: "Maiores" },
    { value: "Bb", label: "Si♭ maior", group: "Maiores" },
    { value: "B", label: "Si maior", group: "Maiores" },

    { value: "Cm", label: "Dó menor", group: "Menores" },
    { value: "C#m", label: "Dó# menor", group: "Menores" },
    { value: "Dbm", label: "Ré♭ menor", group: "Menores" },
    { value: "Dm", label: "Ré menor", group: "Menores" },
    { value: "D#m", label: "Ré# menor", group: "Menores" },
    { value: "Ebm", label: "Mi♭ menor", group: "Menores" },
    { value: "Em", label: "Mi menor", group: "Menores" },
    { value: "Fm", label: "Fá menor", group: "Menores" },
    { value: "F#m", label: "Fá# menor", group: "Menores" },
    { value: "Gbm", label: "Sol♭ menor", group: "Menores" },
    { value: "Gm", label: "Sol menor", group: "Menores" },
    { value: "G#m", label: "Sol# menor", group: "Menores" },
    { value: "Abm", label: "Lá♭ menor", group: "Menores" },
    { value: "Am", label: "Lá menor", group: "Menores" },
    { value: "A#m", label: "Lá# menor", group: "Menores" },
    { value: "Bbm", label: "Si♭ menor", group: "Menores" },
    { value: "Bm", label: "Si menor", group: "Menores" }
  ];

  function foldText(text) {
    return String(text || "")
      .normalize("NFD")
      .replace(/[\u0300-\u036f]/g, "")
      .replace(/♭/g, "b")
      .replace(/♯/g, "#")
      .toLowerCase()
      .trim();
  }

  function filterKeys(query) {
    const q = foldText(query);
    if (!q) return MUSICAL_KEYS.slice();

    const scored = [];
    MUSICAL_KEYS.forEach(function (entry, index) {
      const valueFold = foldText(entry.value);
      const labelFold = foldText(entry.label);
      const groupFold = foldText(entry.group);
      let rank = -1;

      if (valueFold === q) rank = 0;
      else if (valueFold.startsWith(q)) rank = 1;
      else if (labelFold.startsWith(q)) rank = 2;
      else if (valueFold.includes(q)) rank = 3;
      else if (labelFold.includes(q) || groupFold.includes(q)) rank = 4;

      if (rank !== -1) scored.push({ entry: entry, rank: rank, index: index });
    });

    scored.sort(function (a, b) {
      return a.rank !== b.rank ? a.rank - b.rank : a.index - b.index;
    });
    return scored.map(function (item) { return item.entry; });
  }

  function parseDurationSeconds(duration) {
    const trimmed = String(duration || "").trim();
    if (!trimmed) return null;
    const match = trimmed.match(/^(\d{1,2}):([0-5]\d)$/);
    if (!match) return null;
    return Number.parseInt(match[1], 10) * 60 + Number.parseInt(match[2], 10);
  }

  function maskDurationInput(raw, prevRaw) {
    const value = String(raw || "");
    const previous = String(prevRaw || "");
    const isDeleting = value.length < previous.length;
    if (!value) return "";

    if (value.includes(":")) {
      const parts = value.split(":");
      const rawMins = parts[0].replace(/\D/g, "").slice(0, 2);
      let rawSecs = parts.slice(1).join("").replace(/\D/g, "").slice(0, 2);
      if (rawSecs.length >= 1 && Number(rawSecs[0]) > 5) rawSecs = "";
      if (isDeleting && rawSecs.length === 0) return rawMins;
      if (!rawMins && !rawSecs) return "";
      const paddedMins = rawMins.length === 1 ? "0" + rawMins : rawMins || "00";
      return paddedMins + ":" + rawSecs;
    }

    const digits = value.replace(/\D/g, "").slice(0, 4);
    if (digits.length <= 2) return digits;
    const mins = digits.slice(0, 2);
    const secs = digits.slice(2, 4);
    if (secs.length >= 1 && Number(secs[0]) > 5) return mins;
    return mins + ":" + secs;
  }

  function normalizeDuration(raw) {
    const trimmed = String(raw || "").trim();
    if (!trimmed) return { ok: true, value: "", error: null };
    const candidate = /^\d{4}$/.test(trimmed)
      ? trimmed.slice(0, 2) + ":" + trimmed.slice(2, 4)
      : trimmed;
    const seconds = parseDurationSeconds(candidate);
    if (seconds === null) {
      return {
        ok: false,
        value: trimmed,
        error: "Use o formato MM:SS para a duração (ex: 04:20)."
      };
    }
    return {
      ok: true,
      value:
        String(Math.floor(seconds / 60)).padStart(2, "0") +
        ":" +
        String(seconds % 60).padStart(2, "0"),
      error: null
    };
  }

  function normalizeKey(raw) {
    const trimmed = String(raw || "").trim();
    if (!trimmed) return { ok: true, value: "", error: null };
    const folded = foldText(trimmed);
    const exact = MUSICAL_KEYS.find(function (entry) {
      return foldText(entry.value) === folded || foldText(entry.label) === folded;
    });
    if (exact) return { ok: true, value: exact.value, error: null };
    return {
      ok: false,
      value: trimmed,
      error: "Selecione um tom válido da lista (maiores e menores)."
    };
  }

  function formatTotalDuration(totalSeconds) {
    const safeTotal = Math.max(0, Math.floor(totalSeconds));
    const hours = Math.floor(safeTotal / 3600);
    const minutes = Math.floor((safeTotal % 3600) / 60);
    const seconds = safeTotal % 60;
    if (hours > 0) {
      return hours + ":" + String(minutes).padStart(2, "0") + ":" + String(seconds).padStart(2, "0");
    }
    return String(minutes).padStart(2, "0") + ":" + String(seconds).padStart(2, "0");
  }

  function notifyChange() {
    global.dispatchEvent(new CustomEvent("repertorio:change"));
  }

  function createStore() {
    let songs = [];
    let sortField = "custom";
    let sortDirection = "asc";

    function loadFromAPI() {
      return fetch("/api/songs")
        .then(function (res) {
          if (res.status === 401) {
            global.location.href = "./login.html";
            return null;
          }
          if (!res.ok) throw new Error("failed to load songs");
          return res.json();
        })
        .then(function (data) {
          if (data && Array.isArray(data.songs)) {
            songs = data.songs;
            notifyChange();
          }
        })
        .catch(function (err) {
          console.error("Erro ao carregar músicas:", err);
        });
    }

    // Hydrate from SQLite immediately on startup.
    loadFromAPI();

    function list() {
      if (sortField === "custom") {
        return songs.slice();
      }
      const dir = sortDirection === "asc" ? 1 : -1;
      return songs.slice().sort(function (a, b) {
        if (sortField === "duration") {
          const secA = parseDurationSeconds(a.duration);
          const secB = parseDurationSeconds(b.duration);
          if (secA === null && secB === null) {
            return a.name.localeCompare(b.name, "pt-BR", { sensitivity: "base" });
          }
          if (secA === null) return 1;
          if (secB === null) return -1;
          if (secA !== secB) return (secA - secB) * dir;
          return a.name.localeCompare(b.name, "pt-BR", { sensitivity: "base" });
        }
        const valA = String(a[sortField] || "");
        const valB = String(b[sortField] || "");
        if (!valA && valB) return 1;
        if (valA && !valB) return -1;
        const primary = valA.localeCompare(valB, "pt-BR", { sensitivity: "base", numeric: true });
        if (primary !== 0) return primary * dir;
        return a.name.localeCompare(b.name, "pt-BR", { sensitivity: "base" });
      });
    }

    function add(payload) {
      const name = String(payload.name || "").trim();
      if (!name) {
        return { ok: false, field: "name", error: "Informe o nome da música." };
      }
      const durationResult = normalizeDuration(payload.duration);
      if (!durationResult.ok) {
        return { ok: false, field: "duration", error: durationResult.error };
      }
      const keyResult = normalizeKey(payload.key);
      if (!keyResult.ok) {
        return { ok: false, field: "key", error: keyResult.error };
      }

      const tempId = "temp-" + Date.now();
      const optimistic = {
        id: tempId,
        name: name,
        duration: durationResult.value,
        key: keyResult.value,
        position: songs.length
      };
      songs.push(optimistic);

      fetch("/api/songs", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          name: optimistic.name,
          duration: optimistic.duration,
          key: optimistic.key
        })
      })
        .then(function (res) {
          if (!res.ok) throw new Error("create failed");
          return res.json();
        })
        .then(function (created) {
          const idx = songs.findIndex(function (item) { return item.id === tempId; });
          if (idx !== -1) songs[idx] = created;
          notifyChange();
        })
        .catch(function () {
          loadFromAPI();
        });

      return { ok: true, song: optimistic };
    }

    function updateField(id, field, rawValue) {
      const song = songs.find(function (item) { return item.id === id; });
      if (!song) return { ok: false, error: "Música não encontrada." };

      let normalizedValue = rawValue;
      if (field === "name") {
        normalizedValue = String(rawValue || "").trim();
        if (!normalizedValue) {
          return { ok: false, error: "O nome da música não pode ficar vazio." };
        }
      } else if (field === "duration") {
        const res = normalizeDuration(rawValue);
        if (!res.ok) return { ok: false, error: res.error };
        normalizedValue = res.value;
      } else if (field === "key") {
        const res = normalizeKey(rawValue);
        if (!res.ok) return { ok: false, error: res.error };
        normalizedValue = res.value;
      } else {
        return { ok: false, error: "Campo inválido." };
      }

      song[field] = normalizedValue;

      fetch("/api/songs/" + encodeURIComponent(id), {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ field: field, value: normalizedValue })
      })
        .then(function (res) {
          if (!res.ok) throw new Error("update failed");
          return res.json();
        })
        .then(function (updated) {
          const idx = songs.findIndex(function (item) { return item.id === id; });
          if (idx !== -1) songs[idx] = updated;
          notifyChange();
        })
        .catch(function () {
          loadFromAPI();
        });

      return { ok: true, song: song };
    }

    function reorder(draggedId, targetId, position) {
      if (!draggedId || !targetId || draggedId === targetId) return false;
      if (sortField !== "custom") {
        songs = list();
        sortField = "custom";
      }
      const fromIndex = songs.findIndex(function (item) { return item.id === draggedId; });
      if (fromIndex === -1) return false;
      const moved = songs.splice(fromIndex, 1)[0];
      const targetIndex = songs.findIndex(function (item) { return item.id === targetId; });
      if (targetIndex === -1) {
        songs.splice(fromIndex, 0, moved);
        return false;
      }
      songs.splice(position === "after" ? targetIndex + 1 : targetIndex, 0, moved);

      const orderedIds = songs.map(function (item) { return item.id; });
      fetch("/api/songs/reorder", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ orderedIds: orderedIds })
      }).catch(function () {
        loadFromAPI();
      });

      return true;
    }

    function remove(id) {
      const index = songs.findIndex(function (item) { return item.id === id; });
      if (index === -1) return null;
      const removed = songs.splice(index, 1)[0];

      fetch("/api/songs/" + encodeURIComponent(id), {
        method: "DELETE"
      }).catch(function () {
        loadFromAPI();
      });

      return { song: removed, index: index };
    }

    function restore(song, index) {
      if (!song) return;
      const safeIndex = Math.max(0, Math.min(index, songs.length));
      songs.splice(safeIndex, 0, song);

      fetch("/api/songs/restore", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(song)
      }).catch(function () {
        loadFromAPI();
      });
    }

    function toggleSort(field) {
      if (sortField === field) {
        sortDirection = sortDirection === "asc" ? "desc" : "asc";
      } else {
        sortField = field;
        sortDirection = "asc";
      }
      return getSort();
    }

    function getSort() {
      return { field: sortField, direction: sortDirection };
    }

    function resetDemo() {
      sortField = "custom";
      sortDirection = "asc";
      fetch("/api/songs/reset", { method: "POST" })
        .then(function (res) {
          if (!res.ok) throw new Error("reset failed");
          return res.json();
        })
        .then(function (data) {
          if (data && Array.isArray(data.songs)) {
            songs = data.songs;
            notifyChange();
          }
        })
        .catch(function () {
          loadFromAPI();
        });
    }

    function getSummary() {
      const totalSeconds = songs.reduce(function (acc, song) {
        const sec = parseDurationSeconds(song.duration);
        return acc + (sec || 0);
      }, 0);
      return {
        count: songs.length,
        totalDuration: formatTotalDuration(totalSeconds)
      };
    }

    return {
      list: list,
      add: add,
      updateField: updateField,
      reorder: reorder,
      remove: remove,
      restore: restore,
      toggleSort: toggleSort,
      getSort: getSort,
      resetDemo: resetDemo,
      getSummary: getSummary
    };
  }

  global.RepertorioStore = {
    MUSICAL_KEYS: MUSICAL_KEYS,
    filterKeys: filterKeys,
    maskDurationInput: maskDurationInput,
    normalizeKey: normalizeKey,
    createStore: createStore
  };
})(window);
