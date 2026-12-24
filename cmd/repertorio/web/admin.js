/**
 * Repertório Admin Panel controller.
 * Manages state, API calls, filtering, and CRUD modals for Users, Bands,
 * Band Memberships, and Songs inside /admin.
 */
(function (global, document) {
  "use strict";

  const t = global.RepertorioI18n.t;

  const state = {
    section: "overview",
    me: null,
    stats: { users: 0, admins: 0, bands: 0, songs: 0, activeSessions: 0 },
    users: [],
    bands: [],
    songs: [],
    userRoleFilter: "all",
    activeBandForMembers: null,
    pendingConfirm: null
  };

  /**
   * Translates a catalog key for use inside an HTML string.
   * @param {string} key Catalog key.
   * @param {Object<string, *>} [params] Placeholder values by name.
   * @returns {string} Escaped text.
   */
  function th(key, params) {
    return escapeHTML(t(key, params));
  }

  /** Returns the translated name of a section, whose key matches its id. */
  function sectionLabel(section) {
    return t("admin." + section);
  }

  // =========================================================================
  // API Helpers
  // =========================================================================

  async function api(method, url, body) {
    const opts = {
      method: method,
      credentials: "same-origin",
      headers: {}
    };
    if (body !== undefined) {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(body);
    }
    const res = await fetch(url, opts);
    let data = null;
    try {
      data = await res.json();
    } catch (_err) {
      data = null;
    }
    if (!res.ok) {
      const msg = (data && data.error) || t("admin.server_error");
      throw new Error(msg);
    }
    return data;
  }

  function showToast(message, isError) {
    const el = document.getElementById("admin-toast");
    el.textContent = message;
    el.classList.toggle("is-error", Boolean(isError));
    el.hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () {
      el.hidden = true;
    }, 3200);
  }

  /**
   * Formats an API timestamp as a calendar date in the current locale, or an em dash if unset.
   * @param {number} unixSeconds Unix timestamp in seconds.
   * @returns {string}
   */
  function formatDate(unixSeconds) {
    if (!unixSeconds) return "—";
    // The API sends seconds; Date expects milliseconds.
    const d = new Date(unixSeconds * 1000);
    if (Number.isNaN(d.getTime())) return "—";
    return d.toLocaleDateString(global.RepertorioI18n.getLocale(), { day: "2-digit", month: "2-digit", year: "numeric" });
  }

  function escapeHTML(str) {
    return String(str || "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  // =========================================================================
  // Data Loading
  // =========================================================================

  async function loadAll() {
    try {
      const [meData, stats, usersRes, bandsRes, songsRes] = await Promise.all([
        api("GET", "/api/auth/me"),
        api("GET", "/api/admin/stats"),
        api("GET", "/api/admin/users"),
        api("GET", "/api/admin/bands"),
        api("GET", "/api/admin/songs")
      ]);
      state.me = meData.user || null;
      state.stats = stats || state.stats;
      state.users = (usersRes && usersRes.users) || [];
      state.bands = (bandsRes && bandsRes.bands) || [];
      state.songs = (songsRes && songsRes.songs) || [];
      renderAll();
    } catch (err) {
      showToast(err.message || t("admin.load_failed"), true);
    }
  }

  // =========================================================================
  // Rendering
  // =========================================================================

  function renderAll() {
    renderAccount();
    renderStats();
    renderOverviewLists();
    renderUsersTable();
    renderBandsTable();
    renderSongsBandFilter();
    renderSongsTable();
  }

  function renderAccount() {
    if (!state.me) return;
    document.getElementById("admin-user-name").textContent = state.me.name || t("admin.administrator");
    document.getElementById("admin-user-email").textContent = state.me.email || "";
  }

  function renderStats() {
    document.getElementById("stat-users").textContent = state.stats.users;
    document.getElementById("stat-admins").textContent = state.stats.admins;
    document.getElementById("stat-bands").textContent = state.stats.bands;
    document.getElementById("stat-songs").textContent = state.stats.songs;
    document.getElementById("stat-sessions").textContent = state.stats.activeSessions;

    document.getElementById("nav-count-users").textContent = state.users.length;
    document.getElementById("nav-count-bands").textContent = state.bands.length;
    document.getElementById("nav-count-songs").textContent = state.songs.length;
  }

  function renderOverviewLists() {
    const usersEl = document.getElementById("overview-recent-users");
    const recentUsers = state.users.slice(0, 5);
    usersEl.innerHTML = recentUsers.length === 0
      ? '<p class="cell-muted">' + th("admin.users_empty") + '</p>'
      : recentUsers.map(function (u) {
          const badge = u.isAdmin
            ? '<span class="badge badge-admin">' + th("admin.admin_badge") + '</span>'
            : '<span class="badge badge-user">' + th("admin.user") + '</span>';
          return (
            '<div class="mini-row">' +
              '<div>' +
                '<div class="mini-row-primary">' + escapeHTML(u.name) + '</div>' +
                '<div class="mini-row-sub">' + escapeHTML(u.email) + '</div>' +
              '</div>' +
              badge +
            '</div>'
          );
        }).join("");

    const bandsEl = document.getElementById("overview-recent-bands");
    const recentBands = state.bands.slice(0, 5);
    bandsEl.innerHTML = recentBands.length === 0
      ? '<p class="cell-muted">' + th("admin.bands_empty") + '</p>'
      : recentBands.map(function (b) {
          return (
            '<div class="mini-row">' +
              '<div>' +
                '<div class="mini-row-primary">' + escapeHTML(b.name) + '</div>' +
                '<div class="mini-row-sub">' + th("admin.member_count", { count: b.memberCount }) + ' · ' + th("admin.song_count", { count: b.songCount }) + '</div>' +
              '</div>' +
              '<span class="badge badge-outline">' + formatDate(b.createdAt) + '</span>' +
            '</div>'
          );
        }).join("");
  }

  function renderUsersTable() {
    const query = (document.getElementById("users-search").value || "").trim().toLowerCase();
    const filtered = state.users.filter(function (u) {
      if (state.userRoleFilter === "admin" && !u.isAdmin) return false;
      if (state.userRoleFilter === "regular" && u.isAdmin) return false;
      if (!query) return true;
      return (
        (u.name || "").toLowerCase().includes(query) ||
        (u.email || "").toLowerCase().includes(query) ||
        (u.phone || "").toLowerCase().includes(query)
      );
    });

    const tbody = document.getElementById("users-tbody");
    if (filtered.length === 0) {
      tbody.innerHTML = '<tr><td colspan="7" class="empty-cell">' + th("admin.users_not_found") + '</td></tr>';
      return;
    }

    tbody.innerHTML = filtered.map(function (u) {
      const isSelf = state.me && state.me.id === u.id;
      const roleBadge = u.isAdmin
        ? '<span class="badge badge-admin">' + th("admin.admin_badge") + '</span>'
        : '<span class="badge badge-user">' + th("admin.user") + '</span>';
      return (
        '<tr>' +
          '<td class="cell-primary">' + escapeHTML(u.name) + (isSelf ? ' <span class="badge badge-sky">' + th("admin.you") + '</span>' : '') + '</td>' +
          '<td>' + escapeHTML(u.email) + '</td>' +
          '<td class="cell-muted">' + (u.phone ? escapeHTML(u.phone) : '—') + '</td>' +
          '<td>' + roleBadge + '</td>' +
          '<td class="col-num">' + u.bandCount + '</td>' +
          '<td class="cell-muted">' + formatDate(u.createdAt) + '</td>' +
          '<td class="col-actions">' +
            '<div class="row-actions">' +
              '<button type="button" class="btn btn-ghost btn-sm" data-edit-user="' + escapeHTML(u.id) + '">' + th("admin.edit") + '</button>' +
              '<button type="button" class="icon-btn is-danger" data-delete-user="' + escapeHTML(u.id) + '"' + (isSelf ? ' disabled title="' + th("admin.delete_self") + '"' : ' title="' + th("admin.delete_user") + '"') + '>' +
                '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/></svg>' +
              '</button>' +
            '</div>' +
          '</td>' +
        '</tr>'
      );
    }).join("");
  }

  function renderBandsTable() {
    const query = (document.getElementById("bands-search").value || "").trim().toLowerCase();
    const filtered = state.bands.filter(function (b) {
      if (!query) return true;
      return (b.name || "").toLowerCase().includes(query);
    });

    const tbody = document.getElementById("bands-tbody");
    if (filtered.length === 0) {
      tbody.innerHTML = '<tr><td colspan="5" class="empty-cell">' + th("admin.bands_not_found") + '</td></tr>';
      return;
    }

    tbody.innerHTML = filtered.map(function (b) {
      return (
        '<tr>' +
          '<td class="cell-primary">' + escapeHTML(b.name) + '</td>' +
          '<td class="col-num">' +
            '<button type="button" class="badge badge-outline badge-clickable" data-manage-members="' + escapeHTML(b.id) + '">' +
              th("admin.member_count", { count: b.memberCount }) +
            '</button>' +
          '</td>' +
          '<td class="col-num">' + b.songCount + '</td>' +
          '<td class="cell-muted">' + formatDate(b.createdAt) + '</td>' +
          '<td class="col-actions">' +
            '<div class="row-actions">' +
              '<button type="button" class="btn btn-ghost btn-sm" data-manage-members="' + escapeHTML(b.id) + '">' + th("admin.members") + '</button>' +
              '<button type="button" class="btn btn-ghost btn-sm" data-edit-band="' + escapeHTML(b.id) + '">' + th("admin.edit") + '</button>' +
              '<button type="button" class="icon-btn is-danger" data-delete-band="' + escapeHTML(b.id) + '" title="' + th("admin.delete_band") + '">' +
                '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/></svg>' +
              '</button>' +
            '</div>' +
          '</td>' +
        '</tr>'
      );
    }).join("");
  }

  function renderSongsBandFilter() {
    const sel = document.getElementById("songs-band-filter");
    const prev = sel.value || "all";
    sel.innerHTML = '<option value="all">' + th("admin.all_bands") + '</option>' +
      state.bands.map(function (b) {
        return '<option value="' + escapeHTML(b.id) + '">' + escapeHTML(b.name) + '</option>';
      }).join("");
    sel.value = Array.from(sel.options).some(function (o) { return o.value === prev; }) ? prev : "all";
  }

  function renderSongsTable() {
    const query = (document.getElementById("songs-search").value || "").trim().toLowerCase();
    const bandFilter = document.getElementById("songs-band-filter").value;

    const filtered = state.songs.filter(function (s) {
      if (bandFilter !== "all" && s.bandId !== bandFilter) return false;
      if (!query) return true;
      return (
        (s.name || "").toLowerCase().includes(query) ||
        (s.bandName || "").toLowerCase().includes(query) ||
        (s.key || "").toLowerCase().includes(query) ||
        (s.coverArtist || "").toLowerCase().includes(query)
      );
    });

    const tbody = document.getElementById("songs-tbody");
    if (filtered.length === 0) {
      tbody.innerHTML = '<tr><td colspan="8" class="empty-cell">' + th("admin.songs_not_found") + '</td></tr>';
      return;
    }

    tbody.innerHTML = filtered.map(function (s) {
      const bandLabel = s.bandName
        ? '<span class="badge badge-sky">' + escapeHTML(s.bandName) + '</span>'
        : '<span class="cell-muted">' + th("admin.no_band") + '</span>';
      const typeLabel = s.isCover
        ? '<span class="badge badge-outline">' + th("admin.cover") + (s.coverArtist ? ' · ' + escapeHTML(s.coverArtist) : '') + '</span>'
        : '<span class="badge badge-user">' + th("admin.original") + '</span>';
      return (
        '<tr>' +
          '<td class="cell-primary">' + escapeHTML(s.name) + '</td>' +
          '<td>' + bandLabel + '</td>' +
          '<td class="col-num">' + (s.duration ? escapeHTML(s.duration) : '—') + '</td>' +
          '<td>' + (s.key ? '<span class="badge badge-outline">' + escapeHTML(s.key) + '</span>' : '<span class="cell-muted">—</span>') + '</td>' +
          '<td>' + typeLabel + '</td>' +
          '<td class="col-num cell-muted">' + (s.bpm ? escapeHTML(s.bpm) : '—') + '</td>' +
          '<td class="cell-muted">' + (s.tuning ? escapeHTML(s.tuning) : '—') + '</td>' +
          '<td class="col-actions">' +
            '<div class="row-actions">' +
              '<button type="button" class="btn btn-ghost btn-sm" data-edit-song="' + escapeHTML(s.id) + '">' + th("admin.edit") + '</button>' +
              '<button type="button" class="icon-btn is-danger" data-delete-song="' + escapeHTML(s.id) + '" title="' + th("admin.delete_song") + '">' +
                '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/></svg>' +
              '</button>' +
            '</div>' +
          '</td>' +
        '</tr>'
      );
    }).join("");
  }

  // =========================================================================
  // Navigation & Modals
  // =========================================================================

  function switchSection(section) {
    state.section = section;
    document.querySelectorAll(".nav-item").forEach(function (btn) {
      btn.classList.toggle("is-active", btn.dataset.section === section);
    });
    document.querySelectorAll(".admin-section").forEach(function (sec) {
      sec.classList.toggle("is-visible", sec.id === "section-" + section);
    });
    document.getElementById("topbar-section-title").textContent = sectionLabel(section);
    global.RepertorioShell.closeDrawer();
  }

  function openModal(id) {
    const el = document.getElementById(id);
    if (el) el.hidden = false;
  }

  function closeAllModals() {
    document.querySelectorAll(".modal-overlay").forEach(function (el) {
      el.hidden = true;
    });
    state.pendingConfirm = null;
  }

  function openConfirm(message, onConfirm) {
    document.getElementById("confirm-message").textContent = message;
    state.pendingConfirm = onConfirm;
    openModal("modal-confirm");
  }

  // =========================================================================
  // Entity Modal Openers
  // =========================================================================

  function openUserModal(user) {
    const isEdit = Boolean(user);
    document.getElementById("modal-user-title").textContent = t(isEdit ? "admin.edit_user" : "admin.new_user");
    document.getElementById("user-id").value = isEdit ? user.id : "";
    document.getElementById("user-name").value = isEdit ? user.name : "";
    document.getElementById("user-email").value = isEdit ? user.email : "";
    document.getElementById("user-phone").value = isEdit ? (user.phone || "") : "";
    document.getElementById("user-password").value = "";
    document.getElementById("user-password").required = !isEdit;
    document.getElementById("user-password-hint").hidden = !isEdit;
    document.getElementById("user-is-admin").checked = isEdit ? Boolean(user.isAdmin) : false;
    document.getElementById("form-user-error").textContent = "";
    openModal("modal-user");
    document.getElementById("user-name").focus();
  }

  function openBandModal(band) {
    const isEdit = Boolean(band);
    document.getElementById("modal-band-title").textContent = t(isEdit ? "admin.edit_band" : "admin.new_band");
    document.getElementById("band-id").value = isEdit ? band.id : "";
    document.getElementById("band-name").value = isEdit ? band.name : "";
    const ownerField = document.getElementById("band-owner-field");
    ownerField.hidden = isEdit;
    if (!isEdit) {
      const sel = document.getElementById("band-owner");
      sel.innerHTML = '<option value="">' + th("admin.none") + '</option>' +
        state.users.map(function (u) {
          return '<option value="' + escapeHTML(u.id) + '">' + escapeHTML(u.name) + ' (' + escapeHTML(u.email) + ')</option>';
        }).join("");
    }
    document.getElementById("form-band-error").textContent = "";
    openModal("modal-band");
    document.getElementById("band-name").focus();
  }

  async function openBandMembersModal(band) {
    state.activeBandForMembers = band;
    document.getElementById("modal-members-title").textContent = t("admin.members") + " — " + band.name;
    document.getElementById("modal-members-subtitle").textContent = t("admin.members_subtitle");
    document.getElementById("form-members-error").textContent = "";
    openModal("modal-members");
    await refreshBandMembersList();
  }

  /**
   * Reloads the members dialog of the active band: the users still available
   * to add, and one row per current member with its translated role.
   */
  async function refreshBandMembersList() {
    const band = state.activeBandForMembers;
    if (!band) return;
    try {
      const data = await api("GET", "/api/admin/bands/" + encodeURIComponent(band.id) + "/members");
      // The API also returns ended memberships, one per past stay in the band.
      const members = (data.members || []).filter(function (m) { return !m.deletedAt; });
      const memberIds = new Set(members.map(function (m) { return m.userId; }));

      const sel = document.getElementById("member-user-select");
      const available = state.users.filter(function (u) { return !memberIds.has(u.id); });
      if (available.length === 0) {
        sel.innerHTML = '<option value="">' + th("admin.all_users_joined") + '</option>';
        sel.disabled = true;
      } else {
        sel.disabled = false;
        sel.innerHTML = available.map(function (u) {
          return '<option value="' + escapeHTML(u.id) + '">' + escapeHTML(u.name) + ' (' + escapeHTML(u.email) + ')</option>';
        }).join("");
      }

      const listEl = document.getElementById("members-list");
      if (members.length === 0) {
        listEl.innerHTML = '<p class="cell-muted">' + th("admin.members_empty") + '</p>';
        return;
      }
      listEl.innerHTML = members.map(function (m) {
        const nextRole = m.role === "owner" ? "member" : "owner";
        const toggleLabel = t(m.role === "owner" ? "admin.make_member" : "admin.make_owner");
        const badge = m.role === "owner"
          ? '<span class="badge badge-admin">' + th("admin.owner") + '</span>'
          : '<span class="badge badge-user">' + th("admin.member") + '</span>';
        return (
          '<div class="member-row">' +
            '<div>' +
              '<div class="mini-row-primary">' + escapeHTML(m.userName) + ' ' + badge + '</div>' +
              '<div class="mini-row-sub">' + escapeHTML(m.userEmail) + '</div>' +
            '</div>' +
            '<div class="member-actions">' +
              '<button type="button" class="btn btn-outline btn-sm" data-toggle-member-role="' + escapeHTML(m.userId) + '" data-next-role="' + nextRole + '">' + escapeHTML(toggleLabel) + '</button>' +
              '<button type="button" class="icon-btn is-danger" data-remove-member="' + escapeHTML(m.userId) + '" title="' + th("admin.remove_member") + '">' +
                '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>' +
              '</button>' +
            '</div>' +
          '</div>'
        );
      }).join("");
    } catch (err) {
      document.getElementById("form-members-error").textContent = err.message;
    }
  }

  function openSongModal(song) {
    const isEdit = Boolean(song);
    document.getElementById("modal-song-title").textContent = t(isEdit ? "admin.edit_song" : "admin.new_song");
    document.getElementById("song-id").value = isEdit ? song.id : "";
    document.getElementById("song-name").value = isEdit ? song.name : "";
    const bandSel = document.getElementById("song-band");
    if (state.bands.length === 0) {
      bandSel.innerHTML = '<option value="">' + th("admin.song_needs_band") + '</option>';
    } else {
      bandSel.innerHTML = state.bands.map(function (b) {
        return '<option value="' + escapeHTML(b.id) + '">' + escapeHTML(b.name) + '</option>';
      }).join("");
    }
    bandSel.value = isEdit ? (song.bandId || "") : (state.bands[0] ? state.bands[0].id : "");
    document.getElementById("song-duration").value = isEdit ? (song.duration || "") : "";
    document.getElementById("song-key").value = isEdit ? (song.key || "") : "";
    document.getElementById("song-bpm").value = isEdit ? (song.bpm || "") : "";
    document.getElementById("song-tuning").value = isEdit ? (song.tuning || "") : "";
    document.getElementById("song-cover-artist").value = isEdit ? (song.coverArtist || "") : "";
    document.getElementById("song-is-cover").checked = isEdit ? Boolean(song.isCover) : false;
    document.getElementById("form-song-error").textContent = "";
    openModal("modal-song");
    document.getElementById("song-name").focus();
  }

  // =========================================================================
  // Event Wiring
  // =========================================================================

  function bindEvents() {
    // Sidebar navigation
    document.querySelectorAll(".nav-item").forEach(function (btn) {
      btn.addEventListener("click", function () {
        switchSection(btn.dataset.section);
      });
    });

    document.querySelectorAll("[data-jump]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        switchSection(btn.dataset.jump);
      });
    });

    // Refresh & Logout
    document.getElementById("refresh-all-btn").addEventListener("click", function () {
      loadAll().then(function () { showToast(t("admin.refreshed")); });
    });

    document.getElementById("admin-logout-btn").addEventListener("click", async function () {
      await api("POST", "/api/auth/logout");
      global.location.href = "/login";
    });

    // Filters & search
    document.getElementById("users-search").addEventListener("input", renderUsersTable);
    document.querySelectorAll("[data-user-filter]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        state.userRoleFilter = btn.dataset.userFilter;
        document.querySelectorAll("[data-user-filter]").forEach(function (b) {
          b.classList.toggle("is-active", b === btn);
        });
        renderUsersTable();
      });
    });
    document.getElementById("bands-search").addEventListener("input", renderBandsTable);
    document.getElementById("songs-search").addEventListener("input", renderSongsTable);
    document.getElementById("songs-band-filter").addEventListener("change", renderSongsTable);

    // Primary "New" buttons
    document.getElementById("btn-new-user").addEventListener("click", function () { openUserModal(null); });
    document.getElementById("btn-new-band").addEventListener("click", function () { openBandModal(null); });
    document.getElementById("btn-new-song").addEventListener("click", function () { openSongModal(null); });

    // Modal close buttons & backdrop click
    document.querySelectorAll("[data-close-modal]").forEach(function (btn) {
      btn.addEventListener("click", closeAllModals);
    });
    document.querySelectorAll(".modal-overlay").forEach(function (overlay) {
      overlay.addEventListener("click", function (ev) {
        if (ev.target === overlay) closeAllModals();
      });
    });
    document.addEventListener("keydown", function (ev) {
      if (ev.key === "Escape") closeAllModals();
    });

    // Confirm delete button
    document.getElementById("confirm-ok-btn").addEventListener("click", async function () {
      if (typeof state.pendingConfirm === "function") {
        const fn = state.pendingConfirm;
        closeAllModals();
        await fn();
      }
    });

    // Table delegated actions
    document.getElementById("users-tbody").addEventListener("click", function (ev) {
      const editBtn = ev.target.closest("[data-edit-user]");
      if (editBtn) {
        const u = state.users.find(function (x) { return x.id === editBtn.dataset.editUser; });
        if (u) openUserModal(u);
        return;
      }
      const delBtn = ev.target.closest("[data-delete-user]");
      if (delBtn && !delBtn.disabled) {
        const u = state.users.find(function (x) { return x.id === delBtn.dataset.deleteUser; });
        if (!u) return;
        openConfirm(t("admin.confirm_delete_user", { name: u.name, email: u.email }), async function () {
          try {
            await api("DELETE", "/api/admin/users/" + encodeURIComponent(u.id));
            showToast(t("admin.user_deleted"));
            await loadAll();
          } catch (err) {
            showToast(err.message, true);
          }
        });
      }
    });

    document.getElementById("bands-tbody").addEventListener("click", function (ev) {
      const membersBtn = ev.target.closest("[data-manage-members]");
      if (membersBtn) {
        const b = state.bands.find(function (x) { return x.id === membersBtn.dataset.manageMembers; });
        if (b) openBandMembersModal(b);
        return;
      }
      const editBtn = ev.target.closest("[data-edit-band]");
      if (editBtn) {
        const b = state.bands.find(function (x) { return x.id === editBtn.dataset.editBand; });
        if (b) openBandModal(b);
        return;
      }
      const delBtn = ev.target.closest("[data-delete-band]");
      if (delBtn) {
        const b = state.bands.find(function (x) { return x.id === delBtn.dataset.deleteBand; });
        if (!b) return;
        openConfirm(t("admin.confirm_delete_band", { name: b.name }), async function () {
          try {
            await api("DELETE", "/api/admin/bands/" + encodeURIComponent(b.id));
            showToast(t("admin.band_deleted"));
            await loadAll();
          } catch (err) {
            showToast(err.message, true);
          }
        });
      }
    });

    document.getElementById("songs-tbody").addEventListener("click", function (ev) {
      const editBtn = ev.target.closest("[data-edit-song]");
      if (editBtn) {
        const s = state.songs.find(function (x) { return x.id === editBtn.dataset.editSong; });
        if (s) openSongModal(s);
        return;
      }
      const delBtn = ev.target.closest("[data-delete-song]");
      if (delBtn) {
        const s = state.songs.find(function (x) { return x.id === delBtn.dataset.deleteSong; });
        if (!s) return;
        openConfirm(t("admin.confirm_delete_song", { name: s.name }), async function () {
          try {
            await api("DELETE", "/api/admin/songs/" + encodeURIComponent(s.id));
            showToast(t("admin.song_deleted"));
            await loadAll();
          } catch (err) {
            showToast(err.message, true);
          }
        });
      }
    });

    // Forms: User
    document.getElementById("form-user").addEventListener("submit", async function (ev) {
      ev.preventDefault();
      const errEl = document.getElementById("form-user-error");
      errEl.textContent = "";
      const id = document.getElementById("user-id").value;
      const payload = {
        name: document.getElementById("user-name").value.trim(),
        email: document.getElementById("user-email").value.trim(),
        phone: document.getElementById("user-phone").value.trim(),
        password: document.getElementById("user-password").value,
        isAdmin: document.getElementById("user-is-admin").checked
      };
      try {
        if (id) {
          await api("PUT", "/api/admin/users/" + encodeURIComponent(id), payload);
          showToast(t("admin.user_updated"));
        } else {
          await api("POST", "/api/admin/users", payload);
          showToast(t("admin.user_created"));
        }
        closeAllModals();
        await loadAll();
      } catch (err) {
        errEl.textContent = err.message;
      }
    });

    // Forms: Band
    document.getElementById("form-band").addEventListener("submit", async function (ev) {
      ev.preventDefault();
      const errEl = document.getElementById("form-band-error");
      errEl.textContent = "";
      const id = document.getElementById("band-id").value;
      const name = document.getElementById("band-name").value.trim();
      try {
        if (id) {
          await api("PUT", "/api/admin/bands/" + encodeURIComponent(id), { name: name });
          showToast(t("admin.band_updated"));
        } else {
          const ownerUserId = document.getElementById("band-owner").value;
          await api("POST", "/api/admin/bands", { name: name, ownerUserId: ownerUserId });
          showToast(t("admin.band_created"));
        }
        closeAllModals();
        await loadAll();
      } catch (err) {
        errEl.textContent = err.message;
      }
    });

    // Forms: Band Members
    document.getElementById("form-add-member").addEventListener("submit", async function (ev) {
      ev.preventDefault();
      const band = state.activeBandForMembers;
      const userId = document.getElementById("member-user-select").value;
      const role = document.getElementById("member-role-select").value;
      if (!band || !userId) return;
      document.getElementById("form-members-error").textContent = "";
      try {
        await api("PUT", "/api/admin/bands/" + encodeURIComponent(band.id) + "/members/" + encodeURIComponent(userId), { role: role });
        showToast(t("admin.member_added"));
        await loadAll();
        await refreshBandMembersList();
      } catch (err) {
        document.getElementById("form-members-error").textContent = err.message;
      }
    });

    document.getElementById("members-list").addEventListener("click", async function (ev) {
      const band = state.activeBandForMembers;
      if (!band) return;
      const toggleBtn = ev.target.closest("[data-toggle-member-role]");
      if (toggleBtn) {
        const userId = toggleBtn.dataset.toggleMemberRole;
        const role = toggleBtn.dataset.nextRole;
        try {
          await api("PUT", "/api/admin/bands/" + encodeURIComponent(band.id) + "/members/" + encodeURIComponent(userId), { role: role });
          showToast(t("admin.role_updated"));
          await refreshBandMembersList();
        } catch (err) {
          document.getElementById("form-members-error").textContent = err.message;
        }
        return;
      }
      const removeBtn = ev.target.closest("[data-remove-member]");
      if (removeBtn) {
        const userId = removeBtn.dataset.removeMember;
        try {
          await api("DELETE", "/api/admin/bands/" + encodeURIComponent(band.id) + "/members/" + encodeURIComponent(userId));
          showToast(t("admin.member_removed"));
          await loadAll();
          await refreshBandMembersList();
        } catch (err) {
          document.getElementById("form-members-error").textContent = err.message;
        }
      }
    });

    // Forms: Song
    document.getElementById("form-song").addEventListener("submit", async function (ev) {
      ev.preventDefault();
      const errEl = document.getElementById("form-song-error");
      errEl.textContent = "";
      const id = document.getElementById("song-id").value;
      const payload = {
        bandId: document.getElementById("song-band").value,
        name: document.getElementById("song-name").value.trim(),
        duration: document.getElementById("song-duration").value.trim(),
        key: document.getElementById("song-key").value.trim(),
        bpm: document.getElementById("song-bpm").value.trim(),
        tuning: document.getElementById("song-tuning").value.trim(),
        isCover: document.getElementById("song-is-cover").checked,
        coverArtist: document.getElementById("song-cover-artist").value.trim()
      };
      try {
        if (id) {
          await api("PUT", "/api/admin/songs/" + encodeURIComponent(id), payload);
          showToast(t("admin.song_updated"));
        } else {
          await api("POST", "/api/admin/songs", payload);
          showToast(t("admin.song_created"));
        }
        closeAllModals();
        await loadAll();
      } catch (err) {
        errEl.textContent = err.message;
      }
    });
  }

  let toastTimer = null;

  global.addEventListener("repertorio:lang", function () {
    const titleEl = document.getElementById("topbar-section-title");
    if (titleEl) titleEl.textContent = sectionLabel(state.section);
    // Until the first load finishes, rendering would show "no results" rows.
    if (state.me) renderAll();
  });

  document.addEventListener("DOMContentLoaded", function () {
    bindEvents();
    loadAll();
  });
})(window, document);

/**
 * Invitation modal: creates signup links, optionally tied to a band or email,
 * and lists the pending ones so they can be copied or revoked.
 */
(function (global, document) {
  "use strict";

  const Shell = global.RepertorioShell;
  const t = global.RepertorioI18n.t;

  const openBtn = document.getElementById("create-invite-btn");
  const modal = document.getElementById("modal-invite");
  const form = document.getElementById("form-invite");
  const bandSelect = document.getElementById("invite-band-select");
  const emailInput = document.getElementById("invite-email-input");
  const resultWrap = document.getElementById("invite-result");
  const linkOutput = document.getElementById("invite-link-output");
  const copyBtn = document.getElementById("invite-copy-btn");
  const errorEl = document.getElementById("form-invite-error");
  const submitBtn = document.getElementById("invite-submit-btn");
  const pendingList = document.getElementById("pending-invites-list");

  let invites = [];

  function showError(err) {
    errorEl.textContent = err.message;
  }

  function el(tag, className, text) {
    const node = document.createElement(tag);
    node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  }

  function button(label, className, onClick) {
    const btn = el("button", className, label);
    btn.type = "button";
    btn.addEventListener("click", onClick);
    return btn;
  }

  /**
   * Copies url and confirms it on the button itself. Shell.copyInvite is not
   * used because it reports through #shell-toast, which /admin does not render.
   */
  function copyLink(url, btn) {
    global.navigator.clipboard.writeText(url).then(function () {
      btn.textContent = t("invite.copied");
      setTimeout(function () { btn.textContent = t("band.copy"); }, 1500);
    }).catch(function () {
      // Clipboard blocked: show the link selected so it can be copied by hand.
      linkOutput.value = url;
      resultWrap.hidden = false;
      linkOutput.select();
    });
  }

  function inviteRow(inv) {
    const row = el("div", "band-invite-row");
    const expires = t("band.expires") + " " +
      new Date(inv.expiresAt * 1000).toLocaleDateString(global.RepertorioI18n.getLocale());
    const info = el("div", "band-invite-link");
    info.append(
      el("div", "mini-row-primary", inv.bandName || t("admin.invite_any_band")),
      el("div", "cell-muted", [inv.email, inv.token, expires].filter(Boolean).join(" · "))
    );
    const actions = el("div", "row-actions");
    actions.append(
      button(t("band.copy"), "btn btn-outline btn-sm", function (ev) {
        copyLink(Shell.inviteURL(inv.token), ev.currentTarget);
      }),
      button(t("band.revoke"), "btn btn-ghost btn-sm", function (ev) {
        ev.currentTarget.disabled = true;
        errorEl.textContent = "";
        Shell.api("DELETE", "/api/admin/invites/" + encodeURIComponent(inv.token))
          .catch(showError)
          .finally(loadPendingInvites);
      })
    );
    row.append(info, actions);
    return row;
  }

  function renderInvites() {
    const rows = invites.map(inviteRow);
    if (rows.length === 0) rows.push(el("p", "cell-muted", t("band.no_invites")));
    pendingList.replaceChildren.apply(pendingList, rows);
  }

  function loadPendingInvites() {
    return Shell.api("GET", "/api/admin/invites")
      .then(function (data) {
        invites = data.invites || [];
        renderInvites();
      })
      .catch(showError);
  }

  function loadBands() {
    return Shell.api("GET", "/api/admin/bands")
      .then(function (data) {
        const bands = Array.isArray(data) ? data : (data.bands || []);
        // Keep the server-rendered "none" option, which i18n.js translates.
        bandSelect.length = 1;
        bands.forEach(function (b) { bandSelect.add(new Option(b.name, b.id)); });
      })
      .catch(showError);
  }

  openBtn.addEventListener("click", function () {
    errorEl.textContent = "";
    resultWrap.hidden = true;
    form.reset();
    loadBands();
    loadPendingInvites();
    modal.hidden = false;
  });

  copyBtn.addEventListener("click", function () {
    copyLink(linkOutput.value, copyBtn);
  });

  form.addEventListener("submit", function (event) {
    event.preventDefault();
    errorEl.textContent = "";
    submitBtn.disabled = true;
    Shell.api("POST", "/api/admin/invites", {
      bandId: bandSelect.value,
      email: emailInput.value.trim()
    })
      .then(function (body) {
        linkOutput.value = global.location.origin + body.url;
        resultWrap.hidden = false;
        return loadPendingInvites();
      })
      .catch(showError)
      .finally(function () { submitBtn.disabled = false; });
  });

  global.addEventListener("repertorio:lang", renderInvites);
})(window, document);
