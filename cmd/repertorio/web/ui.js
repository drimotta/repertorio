/**
 * RepertorioUI — element and dialog helpers shared by the pages inside the
 * application shell. Loads after shell.js and i18n.js, before the page script.
 */
(function (global, document) {
  "use strict";

  const Shell = global.RepertorioShell;

  let opener = null; // Element to refocus when the dialog closes.

  /**
   * Creates an element from text, never HTML: names are typed by other users
   * and must not be able to inject markup.
   */
  function el(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  }

  /** Creates a button that never submits the form around it. */
  function button(label, className, onClick) {
    const btn = el("button", className, label);
    btn.type = "button";
    btn.addEventListener("click", onClick);
    return btn;
  }

  /** Opens the dialog with a clean error line and focuses focusTarget. */
  function openModal(id, focusTarget) {
    opener = document.activeElement;
    const modal = document.getElementById(id);
    modal.querySelector(".form-error").textContent = "";
    modal.hidden = false;
    focusTarget.focus();
  }

  /** Closes any open dialog and returns focus to what opened it. */
  function closeModals() {
    document.querySelectorAll(".modal-overlay").forEach(function (m) { m.hidden = true; });
    if (opener && opener.isConnected) opener.focus();
    opener = null;
  }

  /**
   * Runs request() on submit, then closes the dialog, shows the successKey
   * toast, and calls after(). On failure the dialog stays open with the error.
   */
  function bindForm(modalId, successKey, request, after) {
    const modal = document.getElementById(modalId);
    const submit = modal.querySelector("[type=submit]");
    modal.querySelector("form").addEventListener("submit", function (ev) {
      ev.preventDefault();
      submit.disabled = true;
      request()
        .then(function () {
          closeModals();
          Shell.showToast(global.RepertorioI18n.t(successKey));
          return after();
        })
        .catch(function (err) { modal.querySelector(".form-error").textContent = err.message; })
        .finally(function () { submit.disabled = false; });
    });
  }

  document.querySelectorAll("[data-close-modal]").forEach(function (btn) {
    btn.addEventListener("click", closeModals);
  });
  document.addEventListener("keydown", function (ev) {
    if (ev.key === "Escape" && document.querySelector(".modal-overlay:not([hidden])")) closeModals();
  });

  global.RepertorioUI = {
    el: el,
    button: button,
    openModal: openModal,
    closeModals: closeModals,
    bindForm: bindForm
  };
})(window, document);
