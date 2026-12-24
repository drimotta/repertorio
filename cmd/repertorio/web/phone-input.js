/**
 * RepertorioPhone — phone field with a country selector, shared by the sign-up
 * and settings pages. The selector (intl-tel-input) comes from a CDN and may
 * load late or never; until then the field works as a plain text input.
 */
(function (global) {
  "use strict";

  /**
   * Adds the country selector to input and keeps other characters out of it.
   *
   * @param {HTMLInputElement} input
   * @returns {{read: function(): (string|null), set: function(string): void}}
   *   read() returns the number with its country code, "" when blank, or null when it is not valid;
   *   set() replaces it.
   */
  function attach(input) {
    let iti = null;

    function enhance() {
      if (iti || typeof global.intlTelInput !== "function") return;
      iti = global.intlTelInput(input, {
        initialCountry: "br",
        // The flag stands for the country code, which read() puts back.
        nationalMode: true,
        strictMode: true,
        formatOnDisplay: true,
        autoPlaceholder: "polite",
        loadUtils: function () {
          return import("https://cdn.jsdelivr.net/npm/intl-tel-input@25.3.1/build/js/utils.js");
        }
      });
    }

    /**
     * Returns the typed number with its country code. The library adds the code
     * only once its formatting data has loaded, so until then it is added here.
     */
    function fullNumber() {
      const phone = (iti ? iti.getNumber() : input.value).trim();
      if (!iti || phone.startsWith("+")) return phone;
      return "+" + iti.getSelectedCountryData().dialCode + phone.replace(/\D/g, "");
    }

    enhance();
    global.addEventListener("load", enhance);

    input.addEventListener("input", function () {
      const cleaned = input.value.replace(/[^\d+\s()-]/g, "");
      if (input.value !== cleaned) input.value = cleaned;
    });

    return {
      read: function () {
        if (!input.value.trim()) return "";
        const phone = fullNumber();
        // isValidNumber() answers null while its validation data is loading.
        if (iti && iti.isValidNumber() === false) return null;
        return /^\+?[1-9]\d{6,14}$/.test(phone.replace(/[\s()-]/g, "")) ? phone : null;
      },
      set: function (phone) {
        if (iti) iti.setNumber(phone);
        else input.value = phone;
      }
    };
  }

  global.RepertorioPhone = { attach: attach };
})(window);
