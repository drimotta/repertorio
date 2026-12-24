/**
 * Email confirmation page controller for Repertório (/confirm-email/{token}).
 * Confirms the new address only when the button is pressed, since mail scanners
 * open links by themselves.
 */
(function (global, document) {
  "use strict";

  const form = document.getElementById("confirm-email-form");
  if (!form) return;

  const t = global.RepertorioI18n.t;
  const feedback = document.getElementById("confirm-email-feedback");
  const submit = form.querySelector("[type=submit]");

  form.addEventListener("submit", function (event) {
    event.preventDefault();
    feedback.textContent = "";
    submit.disabled = true;

    fetch("/api/auth/confirm-email", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ token: form.dataset.token })
    })
      .then(function (res) {
        return res.json().then(function (body) {
          if (!res.ok) throw new Error(body.error);
        });
      })
      .then(function () {
        form.hidden = true;
        feedback.classList.add("login-feedback--success");
        feedback.textContent = t("settings.confirm_success");
      })
      .catch(function (err) {
        feedback.textContent = err.message;
        submit.disabled = false;
      });
  });
})(window, document);
