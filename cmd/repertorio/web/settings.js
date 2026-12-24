/**
 * Settings page controller for Repertório (/settings).
 * Fills in the account loaded by shell.js and saves each section on its own:
 * profile, email (confirmed through a link), password, and default language.
 */
(function (global, document) {
  "use strict";

  const Shell = global.RepertorioShell;
  const I18n = global.RepertorioI18n;
  const $ = function (id) { return document.getElementById(id); };

  const phoneField = global.RepertorioPhone.attach($("settings-phone"));
  const languageSelect = $("settings-language");

  /**
   * Sends a form when it is submitted, showing the outcome below its fields or,
   * for an error tied to one field, also moving the focus there.
   *
   * @param {string} id Form element id.
   * @param {function(Object<string, string>): Promise<string>} request Receives
   *   the values by field name and resolves to the catalog key of the message to
   *   show. Errors may carry the name of a field in err.field.
   */
  function bindSection(id, request) {
    const form = $(id);
    const message = form.querySelector(".form-error");
    const submit = form.querySelector("[type=submit]");

    function show(text, key) {
      message.textContent = text;
      message.classList.toggle("is-success", Boolean(key));
      // Lets i18n.js translate the message if the language changes.
      if (key) message.dataset.i18n = key;
      else delete message.dataset.i18n;
    }

    form.addEventListener("submit", function (ev) {
      ev.preventDefault();
      show("");
      form.querySelectorAll("[aria-invalid]").forEach(function (input) { input.removeAttribute("aria-invalid"); });
      submit.disabled = true;
      request(Object.fromEntries(new FormData(form)))
        .then(function (key) { show(I18n.t(key), key); })
        .catch(function (err) {
          show(err.message);
          const input = err.field && form.elements.namedItem(err.field);
          if (!input) return;
          input.setAttribute("aria-invalid", "true");
          input.focus();
        })
        .finally(function () { submit.disabled = false; });
    });
    submit.disabled = false;
  }

  function fieldError(field, key) {
    return Object.assign(new Error(I18n.t(key)), { field: field });
  }

  function bindProfile(me) {
    bindSection("profile-form", async function (values) {
      const phone = phoneField.read();
      if (phone === null) throw fieldError("phone", "signup.phone_invalid");
      const saved = await Shell.api("PUT", "/api/account/profile", { name: values.name, phone: phone });
      me.user = saved.user;
      Shell.renderSession(me);
      return "settings.profile_saved";
    });
  }

  function bindEmail() {
    bindSection("email-form", async function (values) {
      await Shell.api("POST", "/api/account/email", values);
      $("email-form").reset();
      return "settings.email_sent";
    });
  }

  function bindPassword() {
    bindSection("password-form", async function (values) {
      if (values.newPassword !== values.passwordConfirm) {
        throw fieldError("passwordConfirm", "signup.password_mismatch");
      }
      await Shell.api("PUT", "/api/account/password", values);
      ["settings-password-current", "settings-password-new", "settings-password-confirm"]
        .forEach(function (id) { $(id).value = ""; });
      return "settings.password_changed";
    });
  }

  function bindLanguage() {
    languageSelect.addEventListener("change", function () {
      const locale = languageSelect.value;
      Shell.saveLanguage(locale)
        .then(function () { Shell.showToast(I18n.t("settings.language_saved")); })
        .catch(function (err) { Shell.showToast(err.message, true); });
      // The language is already registered as being saved, so the shell does not
      // send it a second time when the page changes language.
      I18n.setLocale(locale);
    });
  }

  // The sidebar switcher changes the same setting.
  global.addEventListener("repertorio:lang", function (ev) { languageSelect.value = ev.detail; });

  Shell.ready.then(function (me) {
    $("settings-name").value = me.user.name;
    phoneField.set(me.user.phone || "");
    $("settings-current-email").textContent = me.user.email;
    $("settings-username").value = me.user.email;
    languageSelect.value = I18n.getLocale();
    bindProfile(me);
    bindEmail();
    bindPassword();
    bindLanguage();
  }).catch(function () {
    // shell.js already reported it; the forms stay disabled.
  });
})(window, document);
