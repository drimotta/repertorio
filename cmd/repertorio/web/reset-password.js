/**
 * Reset password page controller for Repertório.
 * Validates password length and confirmation match client-side before posting
 * to POST /api/auth/reset-password.
 */
(function (global, document) {
  "use strict";

  const form = document.getElementById("reset-form");
  if (!form) return;

  const tokenInput = document.getElementById("reset-token");
  const passwordInput = document.getElementById("reset-password");
  const confirmInput = document.getElementById("reset-password-confirm");
  const feedbackEl = document.getElementById("reset-feedback");
  const submitBtn = document.getElementById("reset-submit");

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

    const password = passwordInput.value || "";
    const confirm = confirmInput.value || "";

    if (password.length < 8) {
      feedbackEl.textContent = t("recovery.password_too_short", "A senha deve ter pelo menos 8 caracteres.");
      passwordInput.focus();
      return;
    }
    if (password !== confirm) {
      feedbackEl.textContent = t("recovery.password_mismatch", "As senhas não conferem.");
      confirmInput.focus();
      return;
    }

    submitBtn.disabled = true;

    fetch("/api/auth/reset-password", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        token: tokenInput.value,
        password: password
      })
    })
      .then(function (res) {
        return res.json().then(function (body) {
          if (!res.ok) {
            throw new Error(body.error || t("recovery.invalid_token", "Link inválido ou expirado."));
          }
          return body;
        });
      })
      .then(function (body) {
        feedbackEl.classList.add("login-feedback--success");
        feedbackEl.textContent = body.message || t("recovery.reset_success", "");
        passwordInput.value = "";
        confirmInput.value = "";
        submitBtn.disabled = true;
      })
      .catch(function (err) {
        feedbackEl.classList.remove("login-feedback--success");
        feedbackEl.textContent = err.message;
        submitBtn.disabled = false;
      });
  });
})(window, document);
