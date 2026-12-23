/**
 * Forgot password page controller for Repertório.
 * Submits the email address to POST /api/auth/forgot-password and displays the
 * uniform anti-enumeration confirmation returned by the server.
 */
(function (global, document) {
  "use strict";

  const form = document.getElementById("forgot-form");
  if (!form) return;

  const emailInput = document.getElementById("forgot-email");
  const feedbackEl = document.getElementById("forgot-feedback");
  const submitBtn = document.getElementById("forgot-submit");

  function t(key, fallback) {
    if (global.RepertorioI18n && typeof global.RepertorioI18n.t === "function") {
      const val = global.RepertorioI18n.t(key);
      if (val && val !== key) return val;
    }
    return fallback;
  }

  form.addEventListener("submit", function (event) {
    event.preventDefault();
    feedbackEl.textContent = "";
    feedbackEl.classList.remove("login-feedback--success");

    const email = (emailInput.value || "").trim();
    if (!email) {
      emailInput.focus();
      return;
    }

    submitBtn.disabled = true;

    fetch("/api/auth/forgot-password", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email: email })
    })
      .then(function (res) {
        return res.json().then(function (body) {
          if (!res.ok) {
            throw new Error(body.error || t("recovery.rate_limited", "Erro ao solicitar recuperação."));
          }
          return body;
        });
      })
      .then(function (body) {
        feedbackEl.classList.add("login-feedback--success");
        feedbackEl.textContent = body.message || t("recovery.sent", "");
      })
      .catch(function (err) {
        feedbackEl.classList.remove("login-feedback--success");
        feedbackEl.textContent = err.message;
      })
      .finally(function () {
        submitBtn.disabled = false;
      });
  });
})(window, document);
