/**
 * RepertorioSetlist — dialog that shows a project's setlist and lets owners
 * build it from the band's repertoire. Changes are kept in the dialog until
 * saved, so cancelling discards them.
 */
(function (global, document) {
  "use strict";

  const Shell = global.RepertorioShell;
  const UI = global.RepertorioUI;
  const $ = function (id) { return document.getElementById(id); };

  let project = null;
  let songs = []; // Setlist being edited, in playing order.
  let repertoire = []; // Songs that can be added; empty for read-only viewers.
  let canEdit = false;

  function t(key) {
    return global.RepertorioI18n.t(key);
  }

  function seconds(song) {
    const parts = /^(\d+):(\d\d)$/.exec(song.duration || "");
    return parts ? Number(parts[1]) * 60 + Number(parts[2]) : 0;
  }

  /** Formats seconds like the server does: MM:SS, or H:MM:SS from one hour. */
  function clock(total) {
    const pad = function (n) { return String(n).padStart(2, "0"); };
    const minutes = Math.floor(total / 60);
    const tail = ":" + pad(total % 60);
    if (minutes < 60) return pad(minutes) + tail;
    return Math.floor(minutes / 60) + ":" + pad(minutes % 60) + tail;
  }

  /** Describes a setlist by size and running time. */
  function describe(count, duration) {
    return count + " " + t(count === 1 ? "project.song" : "project.songs") + " · " + duration;
  }

  /**
   * Moves the song at index by step. Focus follows the song so that repeated
   * key presses keep moving it; at either end it goes to the other button.
   */
  function move(index, step) {
    const target = index + step;
    songs.splice(target, 0, songs.splice(index, 1)[0]);
    render();
    const buttons = $("setlist-songs").children[target].querySelectorAll("button");
    const preferred = buttons[step < 0 ? 0 : 1];
    (preferred.disabled ? buttons[step < 0 ? 1 : 0] : preferred).focus();
  }

  function songRow(song, index) {
    const row = UI.el("li", "setlist-song");
    row.append(UI.el("span", "setlist-song-name", song.name));
    row.append(UI.el("span", "cell-muted", [song.key, song.duration].filter(Boolean).join(" · ")));
    if (!canEdit) return row;

    const action = function (iconName, labelKey, onClick) {
      const btn = UI.button("", "icon-btn", onClick);
      btn.append(Shell.icon("fa-solid " + iconName));
      btn.setAttribute("aria-label", t(labelKey) + ": " + song.name);
      btn.title = t(labelKey);
      return btn;
    };
    const up = action("fa-arrow-up", "project.move_up", function () { move(index, -1); });
    const down = action("fa-arrow-down", "project.move_down", function () { move(index, 1); });
    up.disabled = index === 0;
    down.disabled = index === songs.length - 1;
    row.append(up, down, action("fa-xmark", "band.remove", function () {
      songs.splice(index, 1);
      render();
      $("setlist-add").focus();
    }));
    return row;
  }

  function render() {
    if (!project) return;
    const list = $("setlist-songs");
    list.replaceChildren.apply(list, songs.map(songRow));
    $("setlist-summary").textContent = songs.length === 0
      ? t("project.setlist_empty")
      : describe(songs.length, clock(songs.reduce(function (sum, s) { return sum + seconds(s); }, 0)));

    const used = new Set(songs.map(function (s) { return s.id; }));
    const free = repertoire
      .filter(function (s) { return !used.has(s.id); })
      .sort(function (a, b) { return a.name.localeCompare(b.name, "pt-BR", { sensitivity: "base" }); });
    const select = $("setlist-add");
    select.replaceChildren(new Option(t("project.setlist_choose"), ""));
    free.forEach(function (s) { select.append(new Option(s.name, s.id)); });
    select.disabled = free.length === 0;
  }

  /**
   * Opens the dialog for a project. options.title names it, and
   * options.canEdit and options.repertoire control editing.
   */
  function open(target, options) {
    project = target;
    songs = target.setlist.slice();
    canEdit = options.canEdit;
    repertoire = options.repertoire;
    const title = $("modal-setlist-title");
    // The title names the project, so language switches must not reset it.
    title.removeAttribute("data-i18n");
    title.textContent = t("project.setlist") + ": " + options.title;
    $("setlist-add-field").hidden = !canEdit;
    $("modal-setlist").querySelector("[type=submit]").hidden = !canEdit;
    render();
    UI.openModal("modal-setlist", canEdit && !$("setlist-add").disabled
      ? $("setlist-add")
      : $("modal-setlist").querySelector(".modal-footer [data-close-modal]"));
  }

  /** Connects saving: projectURL(id) gives the API path, after() reloads. */
  function init(projectURL, after) {
    UI.bindForm("modal-setlist", "band.saved", function () {
      return Shell.api("PUT", projectURL(project.id) + "/setlist", {
        songIds: songs.map(function (s) { return s.id; })
      });
    }, after);
  }

  $("setlist-add").addEventListener("change", function (ev) {
    const song = repertoire.find(function (s) { return s.id === ev.target.value; });
    if (!song) return;
    songs.push(song);
    render();
    $("setlist-songs").lastElementChild.scrollIntoView({ block: "nearest" });
  });
  global.addEventListener("repertorio:lang", render);

  global.RepertorioSetlist = { init: init, open: open, describe: describe };
})(window, document);
