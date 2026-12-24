/**
 * Repertório UI controller.
 *
 * Connects the two-state pill composer (docs/input-state.jpg), searchable
 * major/minor key combobox, live MM:SS duration mask, sortable and
 * drag-reorderable listing (docs/input-with-listing.jpg), inline editing,
 * and undoable deletion to RepertorioStore.
 */
(function (global, document) {
  "use strict";

  const EDITABLE_FIELD_ORDER = ["name", "duration", "key"];
  const TOAST_DURATION_MS = 5000;

  const StoreAPI = global.RepertorioStore;
  const t = global.RepertorioI18n.t;
  const store = StoreAPI.createStore();

  const elements = {
    meta: document.getElementById("repertoire-meta"),
    composer: document.getElementById("song-composer"),
    composerTrigger: document.getElementById("composer-trigger"),
    composerFields: document.getElementById("composer-fields"),
    inputName: document.getElementById("input-name"),
    inputDuration: document.getElementById("input-duration"),
    inputKey: document.getElementById("input-key"),
    composerKeyToggle: document.getElementById("composer-key-toggle"),
    composerFeedback: document.getElementById("composer-feedback"),
    songList: document.getElementById("song-list"),
    sortMenu: document.getElementById("sort-menu"),
    sortButtons: Array.from(document.querySelectorAll(".sort-button")),
    keyDropdown: document.getElementById("key-dropdown"),
    toast: document.getElementById("toast"),
    toastMessage: document.getElementById("toast-message"),
    toastUndo: document.getElementById("toast-undo")
  };

  let lastDeleted = null;
  let toastTimer = null;
  let draggedSongId = null;
  let activeDropRow = null;
  let activeDropPosition = null;

  /* ========================================================================
     MM:SS Duration Input Mask Helper
     ======================================================================== */

  /**
   * Attaches live MM:SS masking to a duration text input so typed or pasted
   * digits always stay in canonical MM:SS format without breaking Backspace.
   *
   * @param {HTMLInputElement} input - Duration field (composer or inline editor).
   */
  function attachDurationMask(input) {
    let previousValue = input.value;

    input.addEventListener("input", function () {
      const masked = StoreAPI.maskDurationInput(input.value, previousValue);
      if (masked !== input.value) {
        input.value = masked;
      }
      previousValue = input.value;
    });

    input.addEventListener("focus", function () {
      previousValue = input.value;
    });
  }

  /* ========================================================================
     Shared Searchable Major/Minor Key Dropdown (Combobox)
     ======================================================================== */

  /**
   * Floating searchable dropdown shared by both the pill composer's "Tom" input
   * and inline table editing so the popover is never clipped by overflow rules.
   */
  const keyDropdown = (function () {
    let activeInput = null;
    let onSelectCallback = null;
    let filtered = [];
    let highlightedIndex = 0;

    /**
     * Positions the fixed dropdown directly below (or above, if near the bottom
     * viewport edge) the currently attached text input.
     */
    function position() {
      if (!activeInput) return;
      const rect = activeInput.getBoundingClientRect();
      const dropdownWidth = Math.max(204, rect.width + 24);
      const viewportHeight = global.innerHeight;
      // The on-screen keyboard covers part of the page without resizing it.
      const visible = global.visualViewport;
      const visibleTop = visible ? visible.offsetTop : 0;
      const visibleBottom = visible ? visibleTop + visible.height : viewportHeight;
      const viewportWidth = global.innerWidth;
      const estimatedHeight = 268;

      const openAbove =
        rect.bottom + estimatedHeight + 10 > visibleBottom &&
        rect.top - visibleTop > visibleBottom - rect.bottom;
      const room = openAbove ? rect.top - visibleTop : visibleBottom - rect.bottom;
      elements.keyDropdown.style.maxHeight =
        Math.max(120, Math.min(estimatedHeight, room - 16)) + "px";

      const left = Math.max(
        10,
        Math.min(rect.left - 8, viewportWidth - dropdownWidth - 10)
      );

      elements.keyDropdown.style.width = dropdownWidth + "px";
      elements.keyDropdown.style.left = left + "px";

      if (openAbove) {
        elements.keyDropdown.style.top = "auto";
        elements.keyDropdown.style.bottom = viewportHeight - rect.top + 8 + "px";
      } else {
        elements.keyDropdown.style.bottom = "auto";
        elements.keyDropdown.style.top = rect.bottom + 8 + "px";
      }
    }

    /**
     * Renders grouped Maiores / Menores options matching the input's query.
     *
     * @param {string} query - Current search text in the attached input.
     */
    function renderOptions(query) {
      filtered = StoreAPI.filterKeys(query);
      if (highlightedIndex >= filtered.length) {
        highlightedIndex = 0;
      }

      elements.keyDropdown.textContent = "";

      if (filtered.length === 0) {
        const empty = document.createElement("div");
        empty.className = "key-dropdown-empty";
        empty.textContent = t("key.not_found");
        elements.keyDropdown.appendChild(empty);
        return;
      }

      const currentVal = activeInput ? activeInput.value.trim().toLowerCase() : "";
      const hasQuery = Boolean(String(query || "").trim());
      const fragment = document.createDocumentFragment();
      let lastGroup = null;

      filtered.forEach(function (entry, idx) {
        // Show "Maiores" / "Menores" group headers when browsing the full catalog.
        if (!hasQuery && entry.group !== lastGroup) {
          lastGroup = entry.group;
          const groupHeader = document.createElement("div");
          groupHeader.className = "key-dropdown-group";
          groupHeader.textContent = entry.group;
          fragment.appendChild(groupHeader);
        }

        const option = document.createElement("button");
        option.type = "button";
        option.className = "key-dropdown-option";
        option.setAttribute("role", "option");
        option.dataset.keyValue = entry.value;
        option.dataset.optionIndex = String(idx);

        const isSelected = entry.value.toLowerCase() === currentVal;
        option.setAttribute("aria-selected", String(isSelected));
        if (idx === highlightedIndex) {
          option.classList.add("is-highlighted");
        }

        const symbol = document.createElement("span");
        symbol.className = "key-dropdown-symbol";
        symbol.textContent = entry.value;

        const label = document.createElement("span");
        label.className = "key-dropdown-label";
        label.textContent = entry.label;

        option.appendChild(symbol);
        option.appendChild(label);
        fragment.appendChild(option);
      });

      elements.keyDropdown.appendChild(fragment);
    }

    /**
     * Updates the highlighted keyboard option and scrolls it into view.
     *
     * @param {number} nextIndex
     */
    function setHighlight(nextIndex) {
      if (filtered.length === 0) return;
      highlightedIndex =
        ((nextIndex % filtered.length) + filtered.length) % filtered.length;

      const options = elements.keyDropdown.querySelectorAll(
        ".key-dropdown-option"
      );
      options.forEach(function (el) {
        const isCurrent = Number(el.dataset.optionIndex) === highlightedIndex;
        el.classList.toggle("is-highlighted", isCurrent);
        if (isCurrent) {
          el.scrollIntoView({ block: "nearest" });
        }
      });
    }

    /**
     * Opens the searchable key dropdown attached to a specific input element.
     *
     * @param {HTMLInputElement} input - Key input field.
     * @param {function(string): void} onSelect - Called with the chosen key symbol.
     * @param {boolean} [showAll=false] - Show full catalog even if input has a value.
     */
    function open(input, onSelect, showAll) {
      activeInput = input;
      onSelectCallback = onSelect;
      highlightedIndex = 0;

      const query = showAll ? "" : input.value;
      renderOptions(query);
      position();

      elements.keyDropdown.hidden = false;
      input.setAttribute("aria-expanded", "true");
    }

    /**
     * Refreshes the open dropdown options as the user types.
     *
     * @param {HTMLInputElement} input
     */
    function updateQuery(input) {
      if (activeInput !== input) return;
      highlightedIndex = 0;
      renderOptions(input.value);
      position();
    }

    /**
     * Closes the dropdown if currently open.
     *
     * @param {HTMLInputElement} [onlyIfInput] - Optionally close only for this input.
     */
    function close(onlyIfInput) {
      if (onlyIfInput && activeInput !== onlyIfInput) return;
      if (activeInput) {
        activeInput.setAttribute("aria-expanded", "false");
      }
      activeInput = null;
      onSelectCallback = null;
      elements.keyDropdown.hidden = true;
    }

    /**
     * Picks a key option and invokes the attached selection callback.
     *
     * @param {string} value - Canonical key symbol (e.g. "Em", "F#m").
     */
    function selectValue(value) {
      const targetInput = activeInput;
      const callback = onSelectCallback;
      close();
      if (targetInput) {
        targetInput.value = value;
      }
      if (typeof callback === "function") {
        callback(value);
      }
    }

    /**
     * Handles ArrowDown, ArrowUp, Enter, and Escape keyboard navigation while
     * the dropdown is open for the given input.
     *
     * @param {KeyboardEvent} event
     * @param {HTMLInputElement} input
     * @returns {boolean} True when the event was handled by the dropdown.
     */
    function handleKeydown(event, input) {
      if (activeInput !== input || elements.keyDropdown.hidden) {
        if (event.key === "ArrowDown") {
          event.preventDefault();
          open(input, onSelectCallback, false);
          return true;
        }
        return false;
      }

      if (event.key === "ArrowDown") {
        event.preventDefault();
        setHighlight(highlightedIndex + 1);
        return true;
      }

      if (event.key === "ArrowUp") {
        event.preventDefault();
        setHighlight(highlightedIndex - 1);
        return true;
      }

      if (event.key === "Escape") {
        event.preventDefault();
        close();
        return true;
      }

      if (event.key === "Enter" && filtered.length > 0) {
        const chosen = filtered[highlightedIndex];
        const typed = input.value.trim();
        // If the user already selected the exact key in the composer, let Enter
        // submit the form rather than getting stuck re-selecting the same key.
        if (
          input === elements.inputKey &&
          typed &&
          typed.toLowerCase() === chosen.value.toLowerCase()
        ) {
          close();
          return false;
        }
        event.preventDefault();
        selectValue(chosen.value);
        return true;
      }

      return false;
    }

    /**
     * Resolves a partial typed query to the highlighted option when leaving the
     * field with Tab or blur (e.g. typing "f#m" resolves to "F#m").
     *
     * @param {string} raw
     * @returns {string}
     */
    function resolveTopMatch(raw) {
      const trimmed = String(raw || "").trim();
      if (!trimmed) return "";
      const exact = StoreAPI.normalizeKey(trimmed);
      if (exact.ok) return exact.value;
      const matches = StoreAPI.filterKeys(trimmed);
      return matches.length > 0 ? matches[0].value : trimmed;
    }

    // Use mousedown + preventDefault so clicking a dropdown option never blurs
    // an inline cell editor before the selection is applied.
    elements.keyDropdown.addEventListener("mousedown", function (event) {
      const option = event.target.closest(".key-dropdown-option");
      if (!option) return;
      event.preventDefault();
      selectValue(option.dataset.keyValue);
    });

    global.addEventListener("resize", position);
    if (global.visualViewport) global.visualViewport.addEventListener("resize", position);
    global.addEventListener("scroll", position, true);

    return {
      open: open,
      updateQuery: updateQuery,
      close: close,
      handleKeydown: handleKeydown,
      resolveTopMatch: resolveTopMatch,
      isOpenFor: function (input) {
        return activeInput === input && !elements.keyDropdown.hidden;
      }
    };
  })();

  /* ========================================================================
     Pill Composer Controls
     ======================================================================== */

  /**
   * Transitions the pill composer between its collapsed prompt ("Adicionar
   * música...") and its expanded segmented inputs ("Nome | MM:SS | Tom (+)").
   *
   * @param {"idle"|"active"} nextState - Desired composer state.
   * @param {boolean} [shouldFocus=false] - Focus the song name field when activating.
   */
  function setComposerState(nextState, shouldFocus) {
    const isActive = nextState === "active";
    elements.composer.dataset.state = nextState;
    elements.composerTrigger.setAttribute("aria-expanded", String(isActive));
    elements.composerFields.setAttribute("aria-hidden", String(!isActive));

    if (!isActive) {
      keyDropdown.close(elements.inputKey);
      clearComposerError();
    } else if (shouldFocus) {
      elements.inputName.focus();
    }
  }

  /**
   * Checks whether all three composer inputs are empty so clicking outside
   * only collapses the pill when no in-progress text would be hidden.
   *
   * @returns {boolean} True when all composer inputs are blank.
   */
  function isComposerEmpty() {
    return (
      !elements.inputName.value.trim() &&
      !elements.inputDuration.value.trim() &&
      !elements.inputKey.value.trim()
    );
  }

  /**
   * Reflects whether the composer currently has a song name so the circular "+"
   * submit button switches to solid sky-blue fill.
   */
  function syncComposerReadyState() {
    const hasName = elements.inputName.value.trim().length > 0;
    elements.composer.classList.toggle("is-ready", hasName);
  }

  /**
   * Shows an inline validation error under the pill composer and focuses the
   * offending input.
   *
   * @param {string} message - Validation message in Portuguese.
   * @param {"name"|"duration"|"key"} [field] - Input to focus.
   */
  function showComposerError(message, field) {
    elements.composerFeedback.textContent = message;
    elements.composer.classList.remove("is-invalid");
    void elements.composer.offsetWidth;
    elements.composer.classList.add("is-invalid");

    if (field === "duration") {
      elements.inputDuration.focus();
      elements.inputDuration.select();
    } else if (field === "key") {
      elements.inputKey.focus();
      keyDropdown.open(elements.inputKey, handleComposerKeySelect, false);
    } else if (field === "name") {
      elements.inputName.focus();
    }
  }

  /**
   * Clears any validation feedback displayed under the composer.
   */
  function clearComposerError() {
    elements.composerFeedback.textContent = "";
    elements.composer.classList.remove("is-invalid");
  }

  /**
   * Resets all composer inputs to empty after a successful submission or Escape.
   */
  function resetComposerInputs() {
    elements.inputName.value = "";
    elements.inputDuration.value = "";
    elements.inputKey.value = "";
    keyDropdown.close(elements.inputKey);
    syncComposerReadyState();
    clearComposerError();
  }

  /**
   * Callback invoked when a musical key is chosen from the composer dropdown.
   */
  function handleComposerKeySelect() {
    clearComposerError();
    syncComposerReadyState();
    elements.inputKey.focus();
  }

  /* ========================================================================
     Row Construction
     ======================================================================== */

  /**
   * Renders an editable value span inside a table cell.
   *
   * @param {object} song - Song data object.
   * @param {"name"|"duration"|"key"} field - Column field represented by this cell.
   * @returns {HTMLSpanElement}
   */
  function createEditableValue(song, field) {
    const span = document.createElement("span");
    const rawValue = song[field] || "";
    const isEmpty = rawValue.length === 0;

    span.className = "cell-value";
    if (field === "key" && !isEmpty) {
      span.classList.add("cell-value--key");
    }
    if (isEmpty) {
      span.classList.add("cell-value--empty");
    }

    span.textContent = isEmpty ? "—" : rawValue;
    span.tabIndex = 0;
    span.dataset.songId = song.id;
    span.dataset.field = field;
    span.title = t("list.edit_hint");

    return span;
  }

  /* ========================================================================
     Inline Cell Editing (Name, MM:SS Duration, Searchable Key Dropdown)
     ======================================================================== */

  /**
   * Replaces a cell's display span with an inline editor (with MM:SS mask for
   * duration or the searchable major/minor dropdown for key).
   *
   * @param {HTMLElement} valueEl - The clicked .cell-value span.
   */
  function startInlineEdit(valueEl) {
    const cell = valueEl.closest(".table-cell");
    const row = valueEl.closest(".table-row");
    if (!cell || cell.querySelector(".inline-editor")) {
      return;
    }

    const songId = valueEl.dataset.songId;
    const field = valueEl.dataset.field;
    const song = store.list().find(function (item) {
      return item.id === songId;
    });
    if (!song) {
      return;
    }

    // Temporarily disable row drag while editing text so selecting characters
    // inside the input never accidentally initiates a row drag.
    if (row) {
      row.draggable = false;
    }

    const input = document.createElement("input");
    input.type = "text";
    input.className = "inline-editor";
    input.value = song[field] || "";
    input.autocomplete = "off";

    if (field === "duration") {
      input.classList.add("inline-editor--center");
      input.placeholder = "00:00";
      input.maxLength = 5;
      input.inputMode = "numeric";
      attachDurationMask(input);
    } else if (field === "key") {
      input.classList.add("inline-editor--key");
      input.placeholder = t("composer.key_placeholder");
      input.maxLength = 12;
      input.setAttribute("role", "combobox");
      input.setAttribute("aria-autocomplete", "list");
      input.setAttribute("aria-controls", "key-dropdown");
    } else {
      input.placeholder = t("composer.name_label");
      input.maxLength = 120;
    }

    let finished = false;

    /**
     * Commits the inline edit and optionally advances to an adjacent column.
     *
     * @param {number} [tabDelta=0] - -1 for previous column, +1 for next column.
     * @param {string} [overrideValue] - Value picked directly from dropdown.
     */
    function commit(tabDelta, overrideValue) {
      if (finished) return;
      finished = true;
      keyDropdown.close(input);

      let nextValue =
        overrideValue !== undefined ? overrideValue : input.value;
      if (field === "key") {
        nextValue = keyDropdown.resolveTopMatch(nextValue);
      }

      const result = store.updateField(songId, field, nextValue);
      if (!result.ok) {
        showComposerError(result.error);
        render();
        return;
      }

      clearComposerError();
      render();

      if (tabDelta) {
        const nextIdx = EDITABLE_FIELD_ORDER.indexOf(field) + tabDelta;
        const nextField = EDITABLE_FIELD_ORDER[nextIdx];
        if (nextField) {
          const nextSpan = elements.songList.querySelector(
            '.cell-value[data-song-id="' +
              CSS.escape(songId) +
              '"][data-field="' +
              nextField +
              '"]'
          );
          if (nextSpan) {
            startInlineEdit(nextSpan);
          }
        }
      }
    }

    function cancel() {
      if (finished) return;
      finished = true;
      keyDropdown.close(input);
      clearComposerError();
      render();
    }

    input.addEventListener("keydown", function (event) {
      if (field === "key" && keyDropdown.handleKeydown(event, input)) {
        return;
      }
      if (event.key === "Enter") {
        event.preventDefault();
        commit(0);
      } else if (event.key === "Escape") {
        event.preventDefault();
        cancel();
      } else if (event.key === "Tab") {
        event.preventDefault();
        commit(event.shiftKey ? -1 : 1);
      }
    });

    if (field === "key") {
      input.addEventListener("input", function () {
        if (!keyDropdown.isOpenFor(input)) {
          keyDropdown.open(
            input,
            function (chosen) {
              commit(0, chosen);
            },
            false
          );
        } else {
          keyDropdown.updateQuery(input);
        }
      });
    }

    input.addEventListener("blur", function () {
      commit(0);
    });

    valueEl.replaceWith(input);
    input.focus();
    input.select();

    if (field === "key") {
      keyDropdown.open(
        input,
        function (chosen) {
          commit(0, chosen);
        },
        true
      );
    }
  }

  /* ========================================================================
     Drag-and-Drop Reordering
     ======================================================================== */

  /**
   * Clears visual drop insertion indicators from all rows.
   */
  function clearDropIndicators() {
    if (activeDropRow) {
      activeDropRow.classList.remove("drop-before", "drop-after");
      activeDropRow = null;
      activeDropPosition = null;
    }
  }

  /**
   * Marks the side of row where the dragged song would land.
   *
   * @param {HTMLElement} row - Row under the pointer.
   * @param {number} clientY - Vertical position of the pointer.
   */
  function markDropTarget(row, clientY) {
    const rect = row.getBoundingClientRect();
    const position = clientY < rect.top + rect.height / 2 ? "before" : "after";
    if (activeDropRow === row && activeDropPosition === position) return;
    clearDropIndicators();
    activeDropRow = row;
    activeDropPosition = position;
    row.classList.add(position === "before" ? "drop-before" : "drop-after");
  }

  /** Moves the dragged song to the marked place, if there is one. */
  function dropDraggedSong() {
    const targetId = activeDropRow && activeDropRow.dataset.songId;
    const position = activeDropPosition;
    clearDropIndicators();
    if (draggedSongId && targetId && draggedSongId !== targetId &&
        store.reorder(draggedSongId, targetId, position)) {
      render();
    }
  }

  /**
   * Lets a finger or pen reorder songs by the handle. Touch screens do not
   * support HTML5 drag and drop reliably, and there it would need a long press.
   *
   * @param {HTMLElement} row - Row to move.
   * @param {HTMLElement} handle - Its drag handle.
   */
  function attachTouchDrag(row, handle) {
    const EDGE = 90; // Distance from the top or bottom that scrolls the page.
    const STEP = 9; // Pixels scrolled per frame.
    let pointerY = 0;
    let frame = 0;

    // Runs every frame because the rows move under a finger that stays still
    // while the page scrolls.
    function track() {
      if (!row.isConnected) {
        // The list was rebuilt meanwhile, so this row can no longer be dropped.
        finish(false);
        return;
      }
      if (pointerY < EDGE) global.scrollBy(0, -STEP);
      else if (pointerY > global.innerHeight - EDGE) global.scrollBy(0, STEP);

      // The middle of the list, so that sliding sideways changes nothing.
      const list = elements.songList.getBoundingClientRect();
      const under = document.elementFromPoint(list.left + list.width / 2, pointerY);
      const target = under && under.closest(".table-row");
      if (target && target !== row) markDropTarget(target, pointerY);
      else clearDropIndicators();
      frame = global.requestAnimationFrame(track);
    }

    function finish(drop) {
      if (!frame) return;
      global.cancelAnimationFrame(frame);
      frame = 0;
      row.classList.remove("is-dragging");
      if (drop) dropDraggedSong();
      else clearDropIndicators();
      draggedSongId = null;
    }

    handle.addEventListener("pointerdown", function (event) {
      // The mouse keeps using HTML5 drag and drop, from anywhere in the row.
      if (event.pointerType === "mouse" || draggedSongId) return;
      event.preventDefault();
      handle.setPointerCapture(event.pointerId);
      draggedSongId = row.dataset.songId;
      row.classList.add("is-dragging");
      pointerY = event.clientY;
      frame = global.requestAnimationFrame(track);
    });
    handle.addEventListener("pointermove", function (event) { pointerY = event.clientY; });
    handle.addEventListener("pointerup", function () { finish(true); });
    handle.addEventListener("pointercancel", function () { finish(false); });
  }

  /**
   * Attaches HTML5 drag-and-drop handlers to a table row so repertoire items
   * can be freely reordered with a clear sky-blue drop line indicator.
   *
   * @param {HTMLElement} row - Rendered .table-row element.
   */
  function attachRowDragHandlers(row) {
    row.draggable = true;

    row.addEventListener("dragstart", function (event) {
      // A long press can start this drag on top of one already led by a finger.
      if (draggedSongId || row.querySelector(".inline-editor")) {
        event.preventDefault();
        return;
      }
      draggedSongId = row.dataset.songId;
      row.classList.add("is-dragging");
      if (event.dataTransfer) {
        event.dataTransfer.effectAllowed = "move";
        event.dataTransfer.setData("text/plain", draggedSongId);
      }
    });

    row.addEventListener("dragover", function (event) {
      if (!draggedSongId || row.dataset.songId === draggedSongId) {
        return;
      }
      event.preventDefault();
      if (event.dataTransfer) {
        event.dataTransfer.dropEffect = "move";
      }

      markDropTarget(row, event.clientY);
    });

    row.addEventListener("drop", function (event) {
      event.preventDefault();
      dropDraggedSong();
    });

    row.addEventListener("dragend", function () {
      draggedSongId = null;
      row.classList.remove("is-dragging");
      clearDropIndicators();
    });
  }

  /* ========================================================================
     Undo Toast & Deletion
     ======================================================================== */

  /**
   * Shows the floating undo toast after a song is removed.
   *
   * @param {string} songName - Name of the deleted song.
   */
  function showUndoToast(songName) {
    if (toastTimer) {
      global.clearTimeout(toastTimer);
    }

    elements.toastMessage.textContent = t("list.removed", { name: songName });
    elements.toast.hidden = false;

    toastTimer = global.setTimeout(function () {
      hideToast();
    }, TOAST_DURATION_MS);
  }

  /**
   * Hides the undo toast and clears any pending auto-dismiss timer.
   */
  function hideToast() {
    if (toastTimer) {
      global.clearTimeout(toastTimer);
      toastTimer = null;
    }
    elements.toast.hidden = true;
  }

  /**
   * Deletes a song row with a brief fade-out and exposes an undo action.
   *
   * @param {string} songId - ID of the song to remove.
   * @param {HTMLElement} rowEl - Table row element being removed.
   */
  function handleDeleteSong(songId, rowEl) {
    rowEl.classList.add("is-removing");
    global.setTimeout(function () {
      const removed = store.remove(songId);
      if (!removed) return;
      lastDeleted = removed;
      render();
      showUndoToast(removed.song.name);
    }, 140);
  }

  /* ========================================================================
     Rendering
     ======================================================================== */

  /**
   * Synchronizes the sort menu and the header indicators (aria-sort) with
   * store.getSort().
   * Clears all indicators when the user switches to manual drag order.
   */
  function renderSortHeaders() {
    const sort = store.getSort();
    // The manual order has a single direction, whatever the last sort used.
    elements.sortMenu.value = sort.field === "custom" ? "custom:asc" : sort.field + ":" + sort.direction;
    elements.sortButtons.forEach(function (button) {
      const cell = button.closest(".table-cell");
      if (!cell) return;
      const isCurrent = button.dataset.sort === sort.field;
      if (isCurrent) {
        cell.setAttribute(
          "aria-sort",
          sort.direction === "asc" ? "ascending" : "descending"
        );
      } else {
        cell.setAttribute("aria-sort", "none");
      }
    });
  }

  /**
   * Updates the subtle song count and total duration summary in the header.
   */
  function renderSummary() {
    const summary = store.getSummary();
    if (summary.count === 0) {
      elements.meta.textContent = t("list.count_other", { count: 0 });
      return;
    }
    const countKey = summary.count === 1 ? "list.count_one" : "list.count_other";
    elements.meta.textContent =
      t(countKey, { count: summary.count }) + " · " + summary.totalDuration;
  }

  /**
   * Renders the full repertoire table body, summary metadata, and sort markers.
   */
  function render() {
    const songs = store.list();
    renderSummary();
    renderSortHeaders();

    elements.songList.textContent = "";

    if (songs.length === 0) {
      const empty = document.createElement("div");
      empty.className = "table-empty";
      empty.textContent = t("list.empty");
      elements.songList.appendChild(empty);
      return;
    }

    const fragment = document.createDocumentFragment();

    songs.forEach(function (song) {
      const row = document.createElement("div");
      row.className = "table-row";
      row.setAttribute("role", "row");
      row.dataset.songId = song.id;
      attachRowDragHandlers(row);

      const nameCell = document.createElement("div");
      nameCell.className = "table-cell cell-name";
      nameCell.setAttribute("role", "gridcell");

      const handle = document.createElement("span");
      handle.className = "drag-handle";
      handle.title = t("list.drag");
      handle.setAttribute("aria-hidden", "true");
      handle.appendChild(global.RepertorioShell.icon("fa-solid fa-grip-vertical"));
      attachTouchDrag(row, handle);

      nameCell.appendChild(handle);
      nameCell.appendChild(createEditableValue(song, "name"));

      const durationCell = document.createElement("div");
      durationCell.className = "table-cell cell-duration";
      durationCell.setAttribute("role", "gridcell");
      durationCell.appendChild(createEditableValue(song, "duration"));

      const keyCell = document.createElement("div");
      keyCell.className = "table-cell cell-key";
      keyCell.setAttribute("role", "gridcell");
      keyCell.appendChild(createEditableValue(song, "key"));

      const actionsWrap = document.createElement("span");
      actionsWrap.className = "row-tools";

      const detailsLink = document.createElement("a");
      detailsLink.className = "details-link";
      detailsLink.href = "/details/" + encodeURIComponent(song.id);
      detailsLink.title = t("list.open_details");
      detailsLink.setAttribute("aria-label", t("list.details_of", { name: song.name }));
      detailsLink.appendChild(global.RepertorioShell.icon("fa-solid fa-arrow-up-right-from-square"));
      actionsWrap.appendChild(detailsLink);

      const deleteBtn = document.createElement("button");
      deleteBtn.type = "button";
      deleteBtn.className = "delete-button";
      deleteBtn.dataset.deleteId = song.id;
      deleteBtn.title = t("list.remove_song");
      deleteBtn.setAttribute("aria-label", t("list.remove_named", { name: song.name }));
      deleteBtn.appendChild(global.RepertorioShell.icon("fa-regular fa-trash-can"));
      actionsWrap.appendChild(deleteBtn);

      keyCell.appendChild(actionsWrap);

      row.appendChild(nameCell);
      row.appendChild(durationCell);
      row.appendChild(keyCell);
      fragment.appendChild(row);
    });

    elements.songList.appendChild(fragment);
  }

  /* ========================================================================
     Event Bindings
     ======================================================================== */

  // Attach MM:SS mask to the composer duration field.
  attachDurationMask(elements.inputDuration);

  // Expand pill composer when clicked.
  elements.composerTrigger.addEventListener("click", function () {
    setComposerState("active", true);
  });

  // Searchable key combobox bindings for the composer's "Tom" input.
  elements.inputKey.addEventListener("focus", function () {
    keyDropdown.open(elements.inputKey, handleComposerKeySelect, true);
  });

  elements.inputKey.addEventListener("click", function () {
    if (!keyDropdown.isOpenFor(elements.inputKey)) {
      keyDropdown.open(elements.inputKey, handleComposerKeySelect, true);
    }
  });

  elements.inputKey.addEventListener("input", function () {
    if (!keyDropdown.isOpenFor(elements.inputKey)) {
      keyDropdown.open(elements.inputKey, handleComposerKeySelect, false);
    } else {
      keyDropdown.updateQuery(elements.inputKey);
    }
  });

  elements.inputKey.addEventListener("blur", function () {
    // Allow dropdown mousedown to run before closing; auto-resolve partial match.
    global.setTimeout(function () {
      if (document.activeElement !== elements.inputKey) {
        if (elements.inputKey.value.trim()) {
          elements.inputKey.value = keyDropdown.resolveTopMatch(
            elements.inputKey.value
          );
        }
        keyDropdown.close(elements.inputKey);
      }
    }, 0);
  });

  elements.composerKeyToggle.addEventListener("mousedown", function (event) {
    event.preventDefault();
    if (keyDropdown.isOpenFor(elements.inputKey)) {
      keyDropdown.close(elements.inputKey);
    } else {
      elements.inputKey.focus();
      keyDropdown.open(elements.inputKey, handleComposerKeySelect, true);
    }
  });

  // Keep submit button emphasis synced and support Escape / dropdown keys.
  [elements.inputName, elements.inputDuration, elements.inputKey].forEach(
    function (input) {
      input.addEventListener("input", function () {
        syncComposerReadyState();
        if (elements.composerFeedback.textContent) {
          clearComposerError();
        }
      });

      input.addEventListener("keydown", function (event) {
        if (
          input === elements.inputKey &&
          keyDropdown.handleKeydown(event, elements.inputKey)
        ) {
          return;
        }
        if (event.key === "Escape") {
          event.preventDefault();
          resetComposerInputs();
          setComposerState("idle");
        }
      });
    }
  );

  // Collapse back to the clean idle pill when clicking outside an empty composer.
  document.addEventListener("click", function (event) {
    if (
      elements.composer.dataset.state === "active" &&
      !elements.composer.contains(event.target) &&
      !elements.keyDropdown.contains(event.target)
    ) {
      keyDropdown.close(elements.inputKey);
      if (isComposerEmpty()) {
        setComposerState("idle");
      }
    }
  });

  // Create song on form submission (Enter key or circular "+" button).
  elements.composer.addEventListener("submit", function (event) {
    event.preventDefault();

    if (elements.composer.dataset.state !== "active") {
      setComposerState("active", true);
      return;
    }

    const resolvedKey = elements.inputKey.value.trim()
      ? keyDropdown.resolveTopMatch(elements.inputKey.value)
      : "";

    const result = store.add({
      name: elements.inputName.value,
      duration: elements.inputDuration.value,
      key: resolvedKey
    });

    if (!result.ok) {
      showComposerError(result.error, result.field);
      return;
    }

    resetComposerInputs();
    render();
    elements.inputName.focus();
  });

  // Sort when clicking Nome, Duração, or Tom headers.
  elements.sortButtons.forEach(function (button) {
    button.addEventListener("click", function () {
      store.toggleSort(button.dataset.sort);
      render();
    });
  });

  // The same orders, chosen from the menu that phones show instead of headers.
  elements.sortMenu.addEventListener("change", function () {
    const order = elements.sortMenu.value.split(":");
    store.setSort(order[0], order[1]);
    render();
  });

  // Delegate inline editing and row deletion inside the listing.
  elements.songList.addEventListener("click", function (event) {
    if (event.target.closest(".drag-handle")) {
      return;
    }

    // The details link sits inside the key cell: let the browser follow it
    // without the whole-cell fallback below opening the key dropdown.
    if (event.target.closest(".details-link")) {
      return;
    }

    const deleteBtn = event.target.closest(".delete-button");
    if (deleteBtn) {
      const row = deleteBtn.closest(".table-row");
      if (row) {
        handleDeleteSong(deleteBtn.dataset.deleteId, row);
      }
      return;
    }

    const valueEl = event.target.closest(".cell-value");
    if (valueEl) {
      startInlineEdit(valueEl);
      return;
    }

    const cell = event.target.closest(".table-cell");
    if (cell) {
      const innerValue = cell.querySelector(".cell-value");
      if (innerValue) {
        startInlineEdit(innerValue);
      }
    }
  });

  elements.songList.addEventListener("keydown", function (event) {
    if (
      (event.key === "Enter" || event.key === " ") &&
      event.target.classList.contains("cell-value")
    ) {
      event.preventDefault();
      startInlineEdit(event.target);
    }
  });

  // Undo last deletion.
  elements.toastUndo.addEventListener("click", function () {
    if (!lastDeleted) return;
    store.restore(lastDeleted.song, lastDeleted.index);
    lastDeleted = null;
    hideToast();
    render();
  });

  // Re-render whenever the API store hydrates or confirms an async write.
  global.addEventListener("repertorio:change", render);

  // Row text is built here rather than translated through data-i18n.
  global.addEventListener("repertorio:lang", render);

  // Initial render.
  render();
})(window, document);
