/**
 * Login page controller for Repertório.
 * Submits email and password to POST /api/auth/login and displays the uniform
 * error message returned by the server for any failed login attempt.
 */
(function (global, document) {
  "use strict";

  const form = document.getElementById("login-form");
  const emailInput = document.getElementById("login-email");
  const passwordInput = document.getElementById("login-password");
  const errorEl = document.getElementById("login-error");
  const submitBtn = document.getElementById("login-submit");

  /**
   * Returns where to go after signing in. Only invite pages are accepted from
   * ?next= so a crafted login link cannot redirect users to another site.
   */
  function nextPath() {
    const next = new URLSearchParams(global.location.search).get("next") || "";
    return /^\/signup\/[A-Za-z0-9]+$/.test(next) ? next : "/";
  }

  form.addEventListener("submit", function (event) {
    event.preventDefault();
    errorEl.textContent = "";
    submitBtn.disabled = true;

    fetch("/api/auth/login", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        email: emailInput.value,
        password: passwordInput.value
      })
    })
      .then(function (res) {
        return res.json().then(function (body) {
          if (!res.ok) {
            throw new Error(body.error || global.RepertorioI18n.t("auth.invalid_credentials"));
          }
          return body;
        });
      })
      .then(function () {
        global.location.href = nextPath();
      })
      .catch(function (err) {
        errorEl.textContent = err.message;
        passwordInput.value = "";
        passwordInput.focus();
      })
      .finally(function () {
        submitBtn.disabled = false;
      });
  });
})(window, document);
