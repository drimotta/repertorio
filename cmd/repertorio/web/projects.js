/**
 * Projects page controller for Repertório (/projects).
 * Lists the band's rehearsals, shows, tours, and venues. Members see everything
 * and can open setlists; owners also create, edit, and delete.
 */
(function (global, document) {
  "use strict";

  const Shell = global.RepertorioShell;
  const Setlist = global.RepertorioSetlist;
  const { el, button, openModal, bindForm } = global.RepertorioUI;
  const $ = function (id) { return document.getElementById(id); };
  const NEW_VENUE = "new"; // Select value that reveals the inline venue form.

  let me = null;
  let projects = [];
  let venues = [];
  let songs = [];
  let editing = null; // Project or venue targeted by the open dialog, if any.
  let editingKind = ""; // Kind handled by the project dialog.
  let deleteURL = "";

  function t(key) {
    return global.RepertorioI18n.t(key);
  }

  function bandURL(suffix) {
    return "/api/bands/" + encodeURIComponent(me.currentBandId) + suffix;
  }

  function projectURL(id) {
    return bandURL("/projects/" + encodeURIComponent(id));
  }

  function venueURL(id) {
    return bandURL("/venues/" + encodeURIComponent(id));
  }

  function isOwner() {
    return me.bands.some(function (b) { return b.id === me.currentBandId && b.role === "owner"; });
  }

  function tours() {
    return projects.filter(function (p) { return p.kind === "tour"; });
  }

  function stops() {
    return projects.filter(function (p) { return p.kind !== "tour"; });
  }

  /**
   * Formats a zoneless "YYYY-MM-DDTHH:MM". Date reads it as local time and
   * prints it as local time, so the venue's clock time is shown unchanged.
   */
  function formatDate(startsAt, options) {
    return new Date(startsAt).toLocaleString(global.RepertorioI18n.getLocale(), options);
  }

  /** Returns today as YYYY-MM-DD, comparable with the start of startsAt. */
  function today() {
    const now = new Date();
    return [now.getFullYear(), now.getMonth() + 1, now.getDate()]
      .map(function (n) { return String(n).padStart(2, "0"); }).join("-");
  }

  function titleOf(p) {
    return p.name || t("project.kind_" + p.kind) + " · " + p.venue.name;
  }

  // =========================================================================
  // Rendering
  // =========================================================================

  /** Creates a small button whose accessible name includes its target. */
  function rowButton(labelKey, target, onClick) {
    const btn = button(t(labelKey), "btn btn-ghost btn-sm", onClick);
    btn.setAttribute("aria-label", t(labelKey) + ": " + target);
    return btn;
  }

  function actionsCell(buttons) {
    const cell = el("td", "col-actions");
    const group = el("div", "row-actions");
    group.append.apply(group, buttons);
    cell.append(group);
    return cell;
  }

  function setlistCell(p) {
    const cell = el("td");
    const label = p.summary.count === 0 && isOwner()
      ? t("admin.add")
      : Setlist.describe(p.summary.count, p.summary.totalDuration);
    const btn = button(label, "btn btn-ghost btn-sm", function () {
      Setlist.open(p, { title: titleOf(p), canEdit: isOwner(), repertoire: songs });
    });
    btn.setAttribute("aria-label", t("project.setlist") + ": " + titleOf(p) + ", " + label);
    cell.append(btn);
    return cell;
  }

  function editButtons(p) {
    if (!isOwner()) return [];
    return [
      rowButton("band.edit", titleOf(p), function () { openProject(p.kind, p); }),
      rowButton("project.delete", titleOf(p), function () {
        openDelete(titleOf(p), projectURL(p.id), p.kind === "tour" ? "project.delete_tour_hint" : "");
      })
    ];
  }

  function stopRow(p) {
    const row = el("tr");
    const date = formatDate(p.startsAt, { weekday: "short", day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });
    const kind = el("td");
    kind.append(el("span", p.kind === "show" ? "badge badge-sky" : "badge badge-user", t("project.kind_" + p.kind)));

    const place = el("td");
    if (p.name) place.append(el("div", "cell-primary", p.name));
    place.append(el("div", p.name ? "" : "cell-primary", p.venue.name));
    const where = [p.venue.address, p.venue.city].filter(Boolean).join(", ");
    if (where) place.append(el("div", "cell-muted", where));

    const tour = tours().find(function (x) { return x.id === p.tourId; });
    row.append(el("td", "", date), kind, place, el("td", "", tour ? tour.name : "—"), setlistCell(p), actionsCell(editButtons(p)));
    return row;
  }

  function tourRow(p) {
    const row = el("tr");
    const own = stops().filter(function (s) { return s.tourId === p.id; });
    const dates = el("td");
    if (own.length === 0) dates.textContent = "—";
    own.forEach(function (s) {
      dates.append(el("div", "", formatDate(s.startsAt, { day: "numeric", month: "short" }) + " · " +
        t("project.kind_" + s.kind) + " · " + s.venue.name));
    });
    const add = isOwner() ? [
      rowButton("project.new_rehearsal", p.name, function () { openProject("rehearsal", null, p.id); }),
      rowButton("project.new_show", p.name, function () { openProject("show", null, p.id); })
    ] : [];
    row.append(el("td", "cell-primary", p.name), dates, setlistCell(p), actionsCell(add.concat(editButtons(p))));
    return row;
  }

  function venueRow(v) {
    const row = el("tr");
    row.append(el("td", "cell-primary", v.name), el("td", "", v.address || "—"), el("td", "", v.city || "—"), actionsCell([
      rowButton("band.edit", v.name, function () { openVenue(v); }),
      rowButton("project.delete", v.name, function () { openDelete(v.name, venueURL(v.id), "project.delete_venue_hint"); })
    ]));
    return row;
  }

  /** Fills a table body, showing one message row when there is nothing. */
  function fill(bodyId, rows, emptyKey) {
    const body = $(bodyId);
    if (rows.length === 0) {
      const cell = el("td", "empty-cell", t(emptyKey));
      cell.colSpan = body.closest("table").querySelectorAll("th").length;
      const row = el("tr");
      row.append(cell);
      rows = [row];
    }
    body.replaceChildren.apply(body, rows);
  }

  function render() {
    if (!me) return;
    const from = today();
    const isPast = function (p) { return p.startsAt.slice(0, 10) < from; };
    const past = stops().filter(isPast).reverse(); // Most recent first.
    fill("upcoming-rows", stops().filter(function (p) { return !isPast(p); }).map(stopRow), "project.no_upcoming");
    fill("past-rows", past.map(stopRow), "project.no_upcoming");
    fill("tour-rows", tours().map(tourRow), "project.no_tours");
    fill("venue-rows", venues.map(venueRow), "project.no_venues");
    $("past-section").hidden = past.length === 0;
    $("project-create-actions").hidden = !isOwner();
    $("venues-section").hidden = !isOwner();
  }

  function load() {
    return Promise.all([
      Shell.api("GET", bandURL("/projects")),
      Shell.api("GET", bandURL("/venues")),
      Shell.api("GET", "/api/songs")
    ]).then(function (res) {
      projects = res[0].projects;
      venues = res[1].venues;
      songs = res[2].songs;
      render();
    }).catch(function (err) { Shell.showToast(err.message, true); });
  }

  // =========================================================================
  // Dialogs
  // =========================================================================

  /** Sets a text that also follows later language switches. */
  function setLabel(id, key) {
    $(id).dataset.i18n = key;
    $(id).textContent = t(key);
  }

  function readVenue(prefix) {
    return {
      name: $(prefix + "-name").value.trim(),
      address: $(prefix + "-address").value.trim(),
      city: $(prefix + "-city").value.trim()
    };
  }

  function writeVenue(prefix, venue) {
    ["name", "address", "city"].forEach(function (field) {
      $(prefix + "-" + field).value = venue ? venue[field] : "";
    });
  }

  function fillVenueSelect(current) {
    const select = $("project-venue");
    const options = venues.slice();
    // A venue deleted since stays selectable for the project already using it.
    if (current && !options.some(function (v) { return v.id === current.id; })) options.unshift(current);
    select.replaceChildren(new Option(t("project.choose_venue"), ""));
    options.forEach(function (v) {
      select.append(new Option(v.city ? v.name + " · " + v.city : v.name, v.id));
    });
    select.append(new Option("+ " + t("project.new_venue"), NEW_VENUE));
    select.value = current ? current.id : "";
    toggleNewVenue();
  }

  function toggleNewVenue() {
    $("project-new-venue").hidden = editingKind === "tour" || $("project-venue").value !== NEW_VENUE;
  }

  /** Opens the project dialog to create a kind, or to edit p when given. */
  function openProject(kind, p, tourId) {
    editing = p || null;
    editingKind = kind;
    const isTour = kind === "tour";
    setLabel("modal-project-title", (p ? "project.edit_" : "project.new_") + kind);
    setLabel("project-name-label", isTour ? "project.name" : "project.name_optional");
    document.querySelectorAll("[data-stop-field]").forEach(function (f) { f.hidden = isTour; });

    $("project-name").value = p ? p.name : "";
    $("project-starts-at").value = p ? p.startsAt || "" : "";
    writeVenue("project-venue", null);
    fillVenueSelect(p && p.venue);
    const select = $("project-tour");
    select.replaceChildren(new Option(t("project.no_tour"), ""));
    tours().forEach(function (x) { select.append(new Option(x.name, x.id)); });
    select.value = (p ? p.tourId : tourId) || "";
    openModal("modal-project", isTour ? $("project-name") : $("project-starts-at"));
  }

  function openVenue(v) {
    editing = v || null;
    setLabel("modal-venue-title", v ? "project.edit_venue" : "project.new_venue");
    writeVenue("venue", v);
    openModal("modal-venue", $("venue-name"));
  }

  function openDelete(name, url, hintKey) {
    deleteURL = url;
    $("delete-name").textContent = name;
    $("delete-hint").textContent = hintKey ? t(hintKey) : "";
    openModal("modal-delete", $("modal-delete").querySelector(".modal-footer [data-close-modal]"));
  }

  /**
   * Resolves to the chosen venue ID, first saving a venue typed inline. The new
   * venue is then selected, so retrying after another error does not repeat it.
   */
  function resolveVenue() {
    const chosen = $("project-venue").value;
    if (chosen !== NEW_VENUE) return Promise.resolve(chosen);
    return Shell.api("POST", bandURL("/venues"), readVenue("project-venue")).then(function (venue) {
      venues.push(venue);
      fillVenueSelect(venue);
      return venue.id;
    });
  }

  bindForm("modal-project", "band.saved", function () {
    const target = editing;
    const body = { kind: editingKind, name: $("project-name").value.trim() };
    const save = function () {
      return Shell.api(target ? "PUT" : "POST", target ? projectURL(target.id) : bandURL("/projects"), body);
    };
    if (editingKind === "tour") return save();
    body.startsAt = $("project-starts-at").value;
    body.tourId = $("project-tour").value;
    return resolveVenue().then(function (venueId) {
      body.venueId = venueId;
      return save();
    });
  }, load);

  bindForm("modal-venue", "band.saved", function () {
    return Shell.api(editing ? "PUT" : "POST", editing ? venueURL(editing.id) : bandURL("/venues"), readVenue("venue"));
  }, load);

  bindForm("modal-delete", "project.deleted", function () {
    return Shell.api("DELETE", deleteURL);
  }, load);

  Setlist.init(projectURL, load);

  $("project-venue").addEventListener("change", function () {
    toggleNewVenue();
    if (!$("project-new-venue").hidden) $("project-venue-name").focus();
  });
  ["rehearsal", "show", "tour"].forEach(function (kind) {
    $("new-" + kind + "-btn").addEventListener("click", function () { openProject(kind); });
  });
  $("new-venue-btn").addEventListener("click", function () { openVenue(); });
  global.addEventListener("repertorio:lang", render);

  Shell.ready.then(function (session) {
    // Without a band the shell shows its onboarding form instead of this page.
    if (!session || !session.currentBandId) return;
    me = session;
    load();
  }).catch(function () {}); // The shell already reported the failure.
})(window, document);
