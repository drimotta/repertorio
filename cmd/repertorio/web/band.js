/**
 * Band management page controller for Repertório (/band).
 * Lists members with their band persona and contact details. Members edit their
 * own stage name and instrument; owners also rename the band, edit or remove
 * anyone, change roles, and manage invite links.
 */
(function (global, document) {
  "use strict";

  const Shell = global.RepertorioShell;
  const $ = function (id) { return document.getElementById(id); };

  let me = null;
  let data = null; // Last GET /api/bands/{id} response.
  let editing = null; // Member targeted by the open dialog.
  let opener = null; // Element to refocus when the dialog closes.

  function t(key) {
    return global.RepertorioI18n.t(key);
  }

  function bandPath(suffix) {
    return "/api/bands/" + encodeURIComponent(me.currentBandId) + (suffix || "");
  }

  function isOwner() {
    return data.band.role === "owner";
  }

  /**
   * Creates an element from text, never HTML: names and instruments are typed
   * by other users and must not be able to inject markup.
   */
  function el(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  }

  function button(label, className, onClick) {
    const btn = el("button", className, label);
    btn.type = "button";
    btn.addEventListener("click", onClick);
    return btn;
  }

  // =========================================================================
  // Rendering
  // =========================================================================

  function memberRow(m) {
    const row = el("tr");
    const isSelf = m.userId === me.user.id;

    const name = el("td", "cell-primary", m.name + " ");
    if (isSelf) name.append(el("span", "badge badge-sky", t("band.you")));
    row.append(name, el("td", "", m.stageName || "—"), el("td", "", m.instrument || "—"));

    const role = el("td");
    const owner = m.role === "owner";
    role.append(el("span", owner ? "badge badge-admin" : "badge badge-user", t(owner ? "band.role_owner" : "band.role_member")));

    const contact = el("td", "band-contact");
    contact.append(el("div", "", m.email));
    if (m.phone) contact.append(el("div", "cell-muted", m.phone));

    const actions = el("td", "col-actions");
    const group = el("div", "row-actions");
    if (isOwner() || isSelf) {
      const edit = button(t("band.edit"), "btn btn-ghost btn-sm", function () { openMember(m); });
      edit.setAttribute("aria-label", t("band.edit") + ": " + m.name);
      group.append(edit);
    }
    if (isOwner()) {
      const remove = button(t("band.remove"), "btn btn-ghost btn-sm", function () { openRemove(m); });
      remove.setAttribute("aria-label", t("band.remove") + ": " + m.name);
      group.append(remove);
    }
    actions.append(group);
    row.append(role, contact, actions);
    return row;
  }

  function inviteRow(inv) {
    const row = el("div", "band-invite-row");
    const info = el("div");
    info.append(
      el("div", "band-invite-link", Shell.inviteURL(inv.token)),
      el("div", "cell-muted", t("band.expires") + " " +
        new Date(inv.expiresAt * 1000).toLocaleDateString(global.RepertorioI18n.getLocale()))
    );
    const group = el("div", "row-actions");
    group.append(
      button(t("band.copy"), "btn btn-outline btn-sm", function () { Shell.copyInvite(inv.token); }),
      button(t("band.revoke"), "btn btn-ghost btn-sm", function (ev) {
        ev.target.disabled = true;
        Shell.api("DELETE", bandPath("/invites/" + encodeURIComponent(inv.token)))
          .then(function () { Shell.showToast(t("band.revoked")); })
          .catch(function (err) { Shell.showToast(err.message, true); })
          .finally(load);
      })
    );
    row.append(info, group);
    return row;
  }

  function render() {
    if (!data) return;
    $("band-heading").textContent = data.band.name;
    $("band-rename-btn").hidden = !isOwner();
    $("band-invites-section").hidden = !isOwner();
    $("band-members").replaceChildren.apply($("band-members"), data.members.map(memberRow));
    const invites = (data.invites || []).map(inviteRow);
    if (invites.length === 0) invites.push(el("p", "cell-muted", t("band.no_invites")));
    $("band-invites").replaceChildren.apply($("band-invites"), invites);
  }

  function load() {
    return Shell.api("GET", bandPath())
      .then(function (body) {
        data = body;
        // Keep the sidebar in step after renames and role changes.
        me.bands = me.bands.map(function (b) { return b.id === data.band.id ? data.band : b; });
        Shell.renderSession(me);
        render();
      })
      .catch(function (err) { Shell.showToast(err.message, true); });
  }

  // =========================================================================
  // Dialogs
  // =========================================================================

  function openModal(id, focusTarget) {
    opener = document.activeElement;
    $(id).querySelector(".form-error").textContent = "";
    $(id).hidden = false;
    focusTarget.focus();
  }

  function closeModals() {
    document.querySelectorAll(".modal-overlay").forEach(function (m) { m.hidden = true; });
    if (opener && opener.isConnected) opener.focus();
    opener = null;
  }

  function openMember(m) {
    editing = m;
    $("member-stage-name").value = m.stageName;
    $("member-instrument").value = m.instrument;
    $("member-role").value = m.role;
    $("member-role-field").hidden = !isOwner();
    openModal("modal-member", $("member-stage-name"));
  }

  function openRemove(m) {
    editing = m;
    $("remove-name").textContent = m.name;
    openModal("modal-remove", $("modal-remove").querySelector(".modal-footer [data-close-modal]"));
  }

  /** Runs request() on submit, keeping the dialog open with the error on failure. */
  function bindForm(modalId, successKey, request, after) {
    const modal = $(modalId);
    const submit = modal.querySelector("[type=submit]");
    modal.querySelector("form").addEventListener("submit", function (ev) {
      ev.preventDefault();
      submit.disabled = true;
      request()
        .then(function () {
          closeModals();
          Shell.showToast(t(successKey));
          return (after || load)();
        })
        .catch(function (err) { modal.querySelector(".form-error").textContent = err.message; })
        .finally(function () { submit.disabled = false; });
    });
  }

  function memberPath() {
    return bandPath("/members/" + encodeURIComponent(editing.userId));
  }

  bindForm("modal-rename", "band.saved", function () {
    return Shell.api("PUT", bandPath(), { name: $("rename-name").value.trim() });
  });

  bindForm("modal-member", "band.saved", function () {
    const body = {
      stageName: $("member-stage-name").value.trim(),
      instrument: $("member-instrument").value.trim()
    };
    // The API rejects any role sent by a non-owner, even an unchanged one.
    if (isOwner()) body.role = $("member-role").value;
    return Shell.api("PUT", memberPath(), body);
  });

  bindForm("modal-remove", "band.removed", function () {
    return Shell.api("DELETE", memberPath());
  }, function () {
    // Owners who remove themselves no longer have access to this band.
    if (editing.userId === me.user.id) global.location.href = "/";
    else return load();
  });

  document.querySelectorAll("[data-close-modal]").forEach(function (btn) {
    btn.addEventListener("click", closeModals);
  });
  document.addEventListener("keydown", function (ev) {
    if (ev.key === "Escape" && document.querySelector(".modal-overlay:not([hidden])")) closeModals();
  });

  $("band-rename-btn").addEventListener("click", function () {
    $("rename-name").value = data.band.name;
    openModal("modal-rename", $("rename-name"));
  });
  $("band-invite-btn").addEventListener("click", function (ev) {
    const btn = ev.currentTarget;
    btn.disabled = true;
    Shell.createInvite(me.currentBandId)
      .catch(function (err) { Shell.showToast(err.message, true); })
      .finally(function () { btn.disabled = false; });
  });

  global.addEventListener("repertorio:invite", load);
  global.addEventListener("repertorio:lang", render);

  Shell.ready.then(function (session) {
    // Without a band the shell shows its onboarding form instead of this page.
    if (!session || !session.currentBandId) return;
    me = session;
    load();
  }).catch(function () {}); // The shell already reported the failure.
})(window, document);
