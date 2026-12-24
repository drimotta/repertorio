/**
 * RepertorioDrive — the GDRIVE menu of the song details page. Connects and
 * disconnects the user's Google Drive and uploads files to it; each upload
 * becomes a link of the song.
 */
(function (global, document) {
  "use strict";

  const Shell = global.RepertorioShell;
  const t = global.RepertorioI18n.t;

  const params = new URLSearchParams(global.location.search);
  const songId = document.getElementById("details-form").dataset.songId;

  const wrap = document.querySelector(".gdrive-menu-wrap");
  const menuBtn = document.getElementById("gdrive-btn");
  const menu = document.getElementById("gdrive-dropdown");
  const message = document.getElementById("drive-message");
  const connect = document.getElementById("drive-connect");
  const connectLabel = document.getElementById("drive-connect-label");
  const uploadItems = document.getElementById("drive-upload");
  const account = document.getElementById("drive-account");
  const email = document.getElementById("drive-email");
  const disconnect = document.getElementById("drive-disconnect");
  const fileInput = document.getElementById("drive-file");
  const uploadStatus = document.getElementById("upload-status");

  // What /api/google-drive/callback reports in the page address.
  const OUTCOMES = {
    connected: "drive.connected",
    denied: "drive.denied",
    failed: "drive.failed",
    unavailable: "drive.unavailable"
  };

  let status = null; // Reply of GET /api/google-drive, or null if unknown.
  let category = ""; // Category chosen for the file being picked.
  let uploading = false;

  function setMenu(open) {
    menu.hidden = !open;
    menuBtn.setAttribute("aria-expanded", String(open));
  }

  /** Returns the translation key of the note on top of the menu, if any. */
  function messageKey() {
    if (!status) return "drive.status_failed";
    if (!status.configured) return "drive.unavailable";
    if (!status.connected) return "drive.not_connected";
    return status.needsReconnect ? "drive.needs_reconnect" : "";
  }

  /** Shows the menu entries that match the connection. */
  function render() {
    const key = messageKey();
    const configured = Boolean(status && status.configured);
    const usable = configured && status.connected && !status.needsReconnect;
    message.hidden = !key;
    message.textContent = key ? t(key) : "";
    connect.hidden = !configured || usable;
    connect.href = "/api/google-drive/connect?song=" + encodeURIComponent(songId);
    connectLabel.textContent = configured && status.connected ? t("drive.reconnect") : t("drive.connect");
    uploadItems.hidden = !usable;
    uploadItems.querySelectorAll("button").forEach(function (btn) { btn.disabled = uploading; });
    account.hidden = !(configured && status.connected);
    disconnect.disabled = uploading;
    email.textContent = configured ? status.email : "";
  }

  function loadStatus() {
    return Shell.api("GET", "/api/google-drive")
      .then(function (body) { status = body; })
      .catch(function () { status = null; })
      .then(render);
  }

  function setUploadStatus(text, isError) {
    uploadStatus.textContent = text;
    uploadStatus.classList.toggle("is-error", Boolean(isError));
  }

  /**
   * Posts the file, reporting progress. Uses XMLHttpRequest because fetch
   * cannot tell how much of a request was sent. Rejects with an Error that has
   * the server's code, or without a message when the connection broke.
   */
  function send(file) {
    // The server streams the file to Google as it arrives, so the fields it
    // needs beforehand must come first.
    const form = new FormData();
    form.append("category", category);
    form.append("size", String(file.size));
    form.append("file", file);

    return new Promise(function (resolve, reject) {
      const xhr = new XMLHttpRequest();
      xhr.open("POST", "/api/songs/" + encodeURIComponent(songId) + "/links/upload");
      xhr.responseType = "json";
      xhr.upload.addEventListener("progress", function (ev) {
        if (!ev.lengthComputable) return;
        // 100% is only true once Google confirms, which is when this resolves.
        const percent = Math.min(99, Math.floor((ev.loaded / ev.total) * 100));
        setUploadStatus(t("drive.uploading", { name: file.name, percent: percent }));
      });
      xhr.addEventListener("load", function () {
        if (xhr.status === 201 && xhr.response) return resolve(xhr.response);
        const err = new Error((xhr.response && xhr.response.error) || "");
        err.code = xhr.response && xhr.response.code;
        reject(err);
      });
      xhr.addEventListener("error", function () { reject(new Error("")); });
      xhr.send(form);
    });
  }

  function setUploading(on) {
    uploading = on;
    render();
  }

  function upload(file) {
    const maxMB = Math.floor(status.maxUploadBytes / (1024 * 1024));
    if (!file.size) return setUploadStatus(t("drive.empty_file"), true);
    if (file.size > status.maxUploadBytes) return setUploadStatus(t("drive.too_large", { max: maxMB }), true);

    setUploading(true);
    setUploadStatus(t("drive.uploading", { name: file.name, percent: 0 }));
    send(file)
      .then(function (body) {
        global.RepertorioLinks.add(body.link);
        setUploadStatus(body.shared ? "" : t("drive.not_shared"), true);
        Shell.showToast(t("drive.uploaded", { name: file.name }));
      })
      .catch(function (err) {
        // The server may refuse before reading a large file, which browsers
        // report as a broken connection. The status then has the real reason.
        return loadStatus().then(function () {
          const lostAccess = Boolean(status && status.configured && (!status.connected || status.needsReconnect));
          const reason = lostAccess ? t(messageKey()) : err.message;
          setUploadStatus(reason || t("drive.upload_failed"), true);
          if (lostAccess) setMenu(true);
        });
      })
      .finally(function () { setUploading(false); });
  }

  menuBtn.addEventListener("click", function () { setMenu(menu.hidden); });
  document.addEventListener("click", function (ev) {
    if (!wrap.contains(ev.target)) setMenu(false);
  });
  document.addEventListener("keydown", function (ev) {
    if (ev.key !== "Escape" || menu.hidden) return;
    setMenu(false);
    menuBtn.focus();
  });

  uploadItems.addEventListener("click", function (ev) {
    const item = ev.target.closest("[data-category]");
    if (!item) return;
    category = item.dataset.category;
    setMenu(false);
    fileInput.click();
  });
  fileInput.addEventListener("change", function () {
    const file = fileInput.files[0];
    if (file) upload(file);
    fileInput.value = ""; // Lets the same file be picked again after an error.
  });

  connect.addEventListener("click", function (ev) {
    ev.preventDefault();
    // Google's page replaces this one, so edits would be lost.
    global.RepertorioDetails.savePending().then(function (saved) {
      if (saved) global.location.href = connect.href;
      else setMenu(false);
    });
  });

  disconnect.addEventListener("click", function () {
    disconnect.disabled = true;
    Shell.api("DELETE", "/api/google-drive")
      .then(function (body) {
        Shell.showToast(body.revoked ? t("drive.disconnected") : t("drive.disconnected_locally"), !body.revoked);
      })
      .catch(function (err) { Shell.showToast(err.message, true); })
      .then(loadStatus);
  });

  global.addEventListener("beforeunload", function (ev) {
    if (uploading) ev.preventDefault();
  });
  global.addEventListener("repertorio:lang", render);

  const outcome = params.get("drive");
  if (Object.prototype.hasOwnProperty.call(OUTCOMES, outcome)) {
    Shell.showToast(t(OUTCOMES[outcome]), outcome !== "connected");
    // Reloading or sharing the address must not repeat the message.
    params.delete("drive");
    global.history.replaceState(null, "", global.location.pathname + "?" + params);
  }

  render();
  loadStatus();
})(window, document);
