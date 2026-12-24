/**
 * Join-band page controller for Repertório.
 * Lets a signed-in user redeem a band invite through
 * POST /api/invites/{token}/accept, then opens the band page.
 */
(function (global, document) {
  "use strict";

  const form = document.getElementById("join-form");
  const errorEl = document.getElementById("join-error");
  const submitBtn = document.getElementById("join-submit");

  form.addEventListener("submit", function (event) {
    event.preventDefault();
    errorEl.textContent = "";
    submitBtn.disabled = true;

    fetch("/api/invites/" + encodeURIComponent(form.dataset.token) + "/accept", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        stageName: document.getElementById("signup-stage-name").value.trim(),
        instrument: document.getElementById("signup-instrument").value.trim()
      })
    })
      .then(function (res) {
        return res.json().then(function (body) {
          if (!res.ok) throw new Error(body.error);
        });
      })
      .then(function () {
        global.location.href = "/band";
      })
      .catch(function (err) {
        errorEl.textContent = err.message || global.RepertorioI18n.t("band.request_failed");
      })
      .finally(function () {
        submitBtn.disabled = false;
      });
  });
})(window, document);
