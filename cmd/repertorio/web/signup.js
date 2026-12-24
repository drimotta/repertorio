/**
 * Invite-only sign-up page controller for Repertório.
 * Initializes intl-tel-input for the phone selector (when loaded), toggles the
 * band name input for solo artists, validates password confirmation, and submits
 * registration to POST /api/auth/signup/{token}.
 */
(function (global, document) {
  "use strict";

  const t = global.RepertorioI18n.t;
  const form = document.getElementById("signup-form");
  if (!form) {
    return;
  }

  const token = form.getAttribute("data-token") || "";
  const hasBand = form.getAttribute("data-has-band") === "true";
  const nameInput = document.getElementById("signup-name");
  const emailInput = document.getElementById("signup-email");
  const phoneInput = document.getElementById("signup-phone");
  const passwordInput = document.getElementById("signup-password");
  const confirmInput = document.getElementById("signup-password-confirm");
  const soloToggle = document.getElementById("signup-solo");
  const bandGroup = document.getElementById("signup-band-group");
  const bandInput = document.getElementById("signup-band-name");
  const errorEl = document.getElementById("signup-error");
  const submitBtn = document.getElementById("signup-submit");

  let iti = null;
  function initPhoneInput() {
    if (!phoneInput || iti || typeof global.intlTelInput !== "function") {
      return;
    }
    iti = global.intlTelInput(phoneInput, {
      initialCountry: "br",
      nationalMode: false,
      strictMode: true,
      formatOnDisplay: true,
      autoPlaceholder: "polite",
      loadUtils: function () {
        return import("https://cdn.jsdelivr.net/npm/intl-tel-input@25.3.1/build/js/utils.js");
      }
    });
  }

  initPhoneInput();
  global.addEventListener("load", initPhoneInput);

  if (phoneInput) {
    phoneInput.addEventListener("input", function () {
      const cleaned = phoneInput.value.replace(/[^\d+\s()-]/g, "");
      if (phoneInput.value !== cleaned) {
        phoneInput.value = cleaned;
      }
    });
  }

  if (soloToggle && bandGroup && bandInput) {
    const syncSoloState = function () {
      const isSolo = soloToggle.checked;
      bandGroup.style.display = isSolo ? "none" : "";
      bandInput.disabled = isSolo;
      if (isSolo) {
        bandInput.value = "";
      }
    };
    soloToggle.addEventListener("change", syncSoloState);
    syncSoloState();
  }

  form.addEventListener("submit", function (event) {
    event.preventDefault();
    errorEl.textContent = "";

    const password = passwordInput.value;
    const passwordConfirm = confirmInput.value;
    if (password !== passwordConfirm) {
      errorEl.textContent = t("signup.password_mismatch");
      confirmInput.focus();
      return;
    }

    const soloArtist = soloToggle ? soloToggle.checked : false;
    const bandName = bandInput ? bandInput.value.trim() : "";
    if (!hasBand && !soloArtist && !bandName) {
      errorEl.textContent = t("signup.band_required");
      if (bandInput) {
        bandInput.focus();
      }
      return;
    }

    const rawPhone = phoneInput ? phoneInput.value.trim() : "";
    const phone = iti && typeof iti.getNumber === "function"
      ? iti.getNumber()
      : rawPhone;
    const phoneDigits = phone.replace(/[\s()-]/g, "");
    if (rawPhone) {
      const hasUtilsValid = iti && typeof iti.isValidNumber === "function" ? iti.isValidNumber() : null;
      if (hasUtilsValid === false || !/^\+?[1-9]\d{6,14}$/.test(phoneDigits)) {
        errorEl.textContent = t("signup.phone_invalid");
        if (phoneInput) {
          phoneInput.focus();
        }
        return;
      }
    }

    submitBtn.disabled = true;
    fetch("/api/auth/signup/" + encodeURIComponent(token), {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        name: nameInput.value.trim(),
        email: emailInput.value.trim(),
        phone: phone,
        password: password,
        passwordConfirm: passwordConfirm,
        bandName: bandName,
        soloArtist: soloArtist,
        stageName: document.getElementById("signup-stage-name").value.trim(),
        instrument: document.getElementById("signup-instrument").value.trim()
      })
    })
      .then(function (res) {
        return res.json().then(function (body) {
          if (!res.ok) {
            throw new Error(body.error || t("signup.failed"));
          }
          return body;
        });
      })
      .then(function () {
        global.location.href = "/";
      })
      .catch(function (err) {
        errorEl.textContent = err.message;
      })
      .finally(function () {
        submitBtn.disabled = false;
      });
  });
})(window, document);
