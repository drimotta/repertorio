/**
 * RepertorioDrive — the GDRIVE menu of the song details page. Connects and
 * disconnects the user's Google Drive and uploads files to it. Files go from the
 * browser straight to Google; the server only opens the upload and, once Google
 * has the file, turns it into a link of the song.
 */
(function (global, document) {
  "use strict";

  const Shell = global.RepertorioShell;
  const t = global.RepertorioI18n.t;

  const params = new URLSearchParams(global.location.search);
  const songId = params.get("id") || "";
  const uploadsURL = "/api/songs/" + encodeURIComponent(songId) + "/links/uploads";

  // Pause before asking the server again after the connection dropped.
  const RETRY_DELAY_MS = 2000;

  // Tickets of unfinished uploads, newest last, as [key, ticket] pairs.
  const TICKETS_KEY = "repertorio.driveUploads";
  const MAX_TICKETS = 20;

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

  /** Identifies a file well enough to notice that an upload is being retried. */
  function uploadKey(file) {
    return JSON.stringify([songId, category, file.name, file.size, file.lastModified]);
  }

  function loadTickets() {
    try {
      const saved = JSON.parse(global.localStorage.getItem(TICKETS_KEY));
      return Array.isArray(saved) ? saved.filter(Array.isArray) : [];
    } catch (_) {
      return []; // Storage blocked or damaged: a retry just starts over.
    }
  }

  function recallTicket(key) {
    const entry = loadTickets().find(function (e) { return e[0] === key; });
    return entry ? String(entry[1]) : "";
  }

  /**
   * Keeps the ticket of an unfinished upload, so that picking the file again,
   * even after closing the page, continues it instead of storing a second copy.
   * An empty ticket forgets the upload.
   */
  function rememberTicket(key, ticket) {
    const others = loadTickets().filter(function (e) { return e[0] !== key; });
    if (ticket) others.push([key, ticket]);
    try {
      global.localStorage.setItem(TICKETS_KEY, JSON.stringify(others.slice(-MAX_TICKETS)));
    } catch (_) { /* Storage blocked: uploading still works. */ }
  }

  /**
   * Sends the content to Google, reporting progress. Uses XMLHttpRequest because
   * fetch cannot tell how much of a request was sent. Always resolves: the file
   * may have arrived even when the browser reports an error, for example if it
   * was not allowed to read Google's reply, so finish() has the last word.
   */
  function sendContent(session, file) {
    // No address means Google already has the file from an earlier attempt.
    if (!session.uploadUrl) return Promise.resolve();
    return new Promise(function (resolve) {
      const xhr = new XMLHttpRequest();
      xhr.open("PUT", session.uploadUrl);
      xhr.upload.addEventListener("progress", function (ev) {
        if (!ev.lengthComputable) return;
        // 100% is only true once the server has confirmed the file.
        const percent = Math.min(99, Math.floor((ev.loaded / ev.total) * 100));
        setUploadStatus(t("drive.uploading", { name: file.name, percent: percent }));
      });
      xhr.addEventListener("loadend", resolve);
      xhr.send(file);
    });
  }

  /**
   * Has the server confirm the file and link it to the song. Losing the
   * connection here would leave a file without a link, so it tries again;
   * repeating the request never creates a second link.
   */
  function finish(ticket, attempts) {
    return Shell.api("POST", uploadsURL + "/finish", { ticket: ticket }).catch(function (err) {
      // fetch reports a broken connection as a TypeError; other errors are answers.
      if (!(err instanceof TypeError) || attempts <= 1) throw err;
      return new Promise(function (resolve) { setTimeout(resolve, RETRY_DELAY_MS); })
        .then(function () { return finish(ticket, attempts - 1); });
    });
  }

  /** Uploads the file and resolves to the server's reply with the new link. */
  function send(file) {
    const key = uploadKey(file);
    const request = {
      category: category, name: file.name, type: file.type, size: file.size, ticket: recallTicket(key)
    };
    return Shell.api("POST", uploadsURL, request)
      .then(function (session) {
        rememberTicket(key, session.ticket);
        return sendContent(session, file).then(function () { return finish(session.ticket, 3); });
      })
      .then(function (body) {
        rememberTicket(key, "");
        return body;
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
        // Losing access to Drive needs more than a message: reload the menu so
        // it offers to reconnect.
        return loadStatus().then(function () {
          const lostAccess = Boolean(status && status.configured && (!status.connected || status.needsReconnect));
          // A TypeError carries the browser's own untranslated text.
          const reason = err instanceof TypeError ? t("drive.upload_failed") : err.message;
          setUploadStatus(lostAccess ? t(messageKey()) : reason, true);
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
