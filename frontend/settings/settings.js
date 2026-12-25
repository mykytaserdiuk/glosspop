// GlossPop settings window. Values come from GET /api/settings; every change
// is saved at once with PUT /api/settings (the whole settings object). The
// last viewed pane is kept in localStorage: macOS settings windows reopen on
// the most recently used pane.
(() => {
  "use strict";

  const $ = (sel, root = document) => root.querySelector(sel);
  const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

  // ── Data ─────────────────────────────────────────────────

  const { t, tn } = window.i18n;
  const LANGS = ["de", "en", "uk", "pl", "fr", "es"];
  const langName = (code) => (LANGS.includes(code) ? t("lang." + code) : code);

  // Card preview: index 0 is the right answer (butterfly), the rest are distractors.
  const SAMPLE = {
    de: ["der Schmetterling", "die Biene", "der Käfer", "die Ameise", "die Fliege", "die Spinne"],
    uk: ["метелик", "бджола", "жук", "мураха", "муха", "павук"],
    en: ["butterfly", "bee", "beetle", "ant", "fly", "spider"],
    pl: ["motyl", "pszczoła", "chrząszcz", "mrówka", "mucha", "pająk"],
    fr: ["le papillon", "l’abeille", "le scarabée", "la fourmi", "la mouche", "l’araignée"],
    es: ["la mariposa", "la abeja", "el escarabajo", "la hormiga", "la mosca", "la araña"],
  };
  const OPTION_ORDER = [1, 0, 2, 3, 4, 5]; // where the right answer lands among the options

  const POS = ["noun", "verb", "adj", "adv", "phrase"];
  const posLabel = (pos) => (POS.includes(pos) ? t("pos." + pos) : pos);

  // Filled by load(): { settings, version, dbPath, summary, failed, words, calendarEvents }.
  let data = { settings: null, summary: { Ready: 0 }, failed: [], words: [], calendarEvents: 0 };

  // ── Helpers ──────────────────────────────────────────────

  function setNote(el, text, warning = false) {
    el.textContent = text;
    el.classList.toggle("is-warning", warning);
  }

  // Arrow keys move the selection inside a radio group of buttons.
  function radioKeys(items, select) {
    for (const item of items) {
      item.addEventListener("keydown", (e) => {
        const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key];
        if (!step) return;
        e.preventDefault();
        const next = items[(items.indexOf(item) + step + items.length) % items.length];
        select(next);
        next.focus();
      });
      item.addEventListener("click", () => select(item));
    }
  }

  function check(items, chosen) {
    for (const item of items) {
      const on = item === chosen;
      item.setAttribute("aria-checked", String(on));
      item.tabIndex = on ? 0 : -1;
    }
  }

  const toast = $("#toast");
  let toastTimer;
  function showToast(text) {
    toast.textContent = text;
    toast.hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { toast.hidden = true; }, 3500);
  }
  // Banner below the toolbar after a save; hides after 2 s or on click.
  const savedBanner = $("#saved-banner");
  let savedTimer;
  function hideSaved() {
    clearTimeout(savedTimer);
    savedBanner.classList.add("is-hidden");
  }
  function showSaved() {
    document.documentElement.style.setProperty("--toolbar-h", $(".toolbar").offsetHeight + "px");
    $("#saved-text").textContent = t("settings.saved");
    savedBanner.classList.remove("is-hidden");
    clearTimeout(savedTimer);
    savedTimer = setTimeout(hideSaved, 2000);
  }
  savedBanner.addEventListener("click", hideSaved);

  // JSON request to the Go backend; a non-2xx answer throws its error text.
  async function callAPI(method, path, body) {
    const res = await fetch(path, {
      method, headers: { "Content-Type": "application/json" }, body: body && JSON.stringify(body),
    });
    const json = res.status === 204 ? null : await res.json().catch(() => ({}));
    if (!res.ok) throw Object.assign(new Error((json && json.error) || res.statusText), { status: res.status });
    return json;
  }

  // Opens a sheet and gives the focus back to what had it (e.g. the button
  // that opened it) when the sheet closes; WebKit does not do that itself.
  // A row or button that load() rebuilt meanwhile is found again by its
  // data-focus-key: the close event may come before or after the new list.
  let focusKey = null;
  let focusKeyAt = 0;
  function showSheet(dialog) {
    const opener = document.activeElement;
    dialog.showModal();
    dialog.addEventListener("close", () => {
      const key = opener && opener.dataset ? opener.dataset.focusKey || null : null;
      if (opener && opener.isConnected && opener !== document.body) opener.focus();
      else focusByKey(key);
      focusKey = key;
      focusKeyAt = Date.now();
    }, { once: true });
  }

  function focusByKey(key) {
    const el = key && [...document.querySelectorAll("[data-focus-key]")].find((e) => e.dataset.focusKey === key);
    if (el) el.focus();
  }

  // After load() replaced the lists, focus the new element of the opener that
  // the replaced one had (it is gone when its word or deck was removed).
  function restoreFocus() {
    const key = Date.now() - focusKeyAt < 5000 ? focusKey : null; // only right after the sheet's action
    focusKey = null;
    if (document.activeElement && document.activeElement !== document.body) return;
    focusByKey(key);
  }

  // Asks before a destructive action; resolves to true for the OK button.
  // The Wails webview has no window.confirm(). Esc cancels.
  const confirmDialog = $("#confirm-dialog");
  function confirmSheet(title, text, okLabel) {
    $("#confirm-title").textContent = title;
    $("#confirm-text").textContent = text;
    $("#confirm-ok").textContent = okLabel;
    confirmDialog.returnValue = "";
    showSheet(confirmDialog);
    $("#confirm-cancel").focus();
    return new Promise((resolve) => {
      confirmDialog.addEventListener("close", () => resolve(confirmDialog.returnValue === "ok"), { once: true });
    });
  }

  for (const button of $$("[data-mock]")) {
    button.addEventListener("click", () => showToast(t("settings.not_available", { what: button.dataset.mock })));
  }

  // ── Panes ────────────────────────────────────────────────

  const tabs = $$('[role="tab"]');
  const STORAGE_KEY = "glosspop.settings.pane";

  function selectPane(id, { focus = false } = {}) {
    const tab = tabs.find((t) => t.dataset.pane === id) || tabs[0];
    for (const t of tabs) {
      const active = t === tab;
      t.setAttribute("aria-selected", String(active));
      t.tabIndex = active ? 0 : -1;
      document.getElementById(t.getAttribute("aria-controls")).hidden = !active;
    }
    if (focus) tab.focus();
    const title = document.getElementById(tab.getAttribute("aria-controls")).dataset.title;
    document.title = title;
    try { localStorage.setItem(STORAGE_KEY, tab.dataset.pane); } catch { /* storage may be disabled */ }
    if (location.hash !== "#" + tab.dataset.pane) history.replaceState(null, "", "#" + tab.dataset.pane);
    window.scrollTo(0, 0);
    notifyWindowTitle(title);
  }

  // In the app the native window title follows the pane.
  function notifyWindowTitle(title) {
    if (location.protocol !== "wails:") return;
    fetch("/api/settings/title?t=" + encodeURIComponent(title), { method: "POST" }).catch(() => {});
  }

  for (const tab of tabs) tab.addEventListener("click", () => selectPane(tab.dataset.pane));
  $(".toolbar").addEventListener("keydown", (e) => {
    const i = tabs.indexOf(document.activeElement);
    if (i < 0) return;
    const next = {
      ArrowRight: tabs[(i + 1) % tabs.length],
      ArrowLeft: tabs[(i - 1 + tabs.length) % tabs.length],
      Home: tabs[0],
      End: tabs[tabs.length - 1],
    }[e.key];
    if (!next) return;
    e.preventDefault();
    selectPane(next.dataset.pane, { focus: true });
  });
  window.addEventListener("hashchange", () => selectPane(location.hash.slice(1)));

  // ── Languages (Sprachen) ─────────────────────────────────

  const target = $("#target-lang");
  const source = $("#source-lang");
  for (const select of [target, source]) {
    for (const code of LANGS) select.add(new Option(langName(code), code));
  }
  target.value = "de";
  source.value = "uk";

  function updatePair() {
    const info = $("#pair-info");
    if (target.value === source.value) {
      setNote(info, t("settings.pair_same"), true);
      return;
    }
    // Counts for every pair come with the settings, so the hint is right
    // while choosing, before the change is saved.
    const pair = `${langName(target.value)} → ${langName(source.value)}`;
    const n = (data.pairCounts || {})[`${target.value}:${source.value}`] || 0;
    if (!data.settings) setNote(info, "");
    else setNote(info, n > 0
      ? tn("settings.pair_words", n, { pair })
      : t("settings.pair_empty", { pair }));
    renderPreview();
    updateRetryExample();
  }
  target.addEventListener("change", updatePair);
  source.addEventListener("change", updatePair);
  $("#swap-langs").addEventListener("click", () => {
    [target.value, source.value] = [source.value, target.value];
    updatePair();
  });

  // ── Schedule (Zeitplan) ──────────────────────────────────

  const intervalMin = $("#interval-min");
  const intervalMax = $("#interval-max");
  const intervalInfo = $("#interval-info");
  const intervalDefault = intervalInfo.textContent;
  function updateInterval() {
    const lo = Number(intervalMin.value);
    const hi = Number(intervalMax.value);
    if (!(lo >= 1) || !(hi >= lo)) {
      setNote(intervalInfo, t("settings.interval_order"), true);
    } else if (lo === hi) {
      setNote(intervalInfo, tn("settings.interval_exact", lo));
    } else {
      setNote(intervalInfo, intervalDefault);
    }
  }
  intervalMin.addEventListener("input", updateInterval);
  intervalMax.addEventListener("input", updateInterval);

  const quietOn = $("#quiet-enabled");
  const quietRow = $("#quiet-times");
  function updateQuiet() {
    quietRow.classList.toggle("is-disabled", !quietOn.checked);
    for (const input of $$("input", quietRow)) input.disabled = !quietOn.checked;
  }
  quietOn.addEventListener("change", updateQuiet);

  const days = $$(".weekdays input");
  function updateDays() {
    const n = days.filter((d) => d.checked).length;
    const info = $("#days-info");
    if (n === 0) setNote(info, t("settings.days_none"), true);
    else if (n === 7) setNote(info, t("settings.days_all"));
    else setNote(info, t("settings.days_some", { n }));
  }
  for (const d of days) d.addEventListener("change", updateDays);

  // ── Learning (Lernen) ────────────────────────────────────

  const modes = $$('input[name="modes"]');
  const shareRow = $("#image-share-row");
  const share = $("#image-share");
  function updateModes() {
    const mix = modes.find((m) => m.checked).value === "mix";
    shareRow.classList.toggle("is-disabled", !mix);
    share.disabled = !mix;
  }
  for (const m of modes) m.addEventListener("change", updateModes);
  share.addEventListener("input", () => { $("#image-share-value").textContent = share.value + " %"; });
  const prepShare = $("#preposition-share");
  prepShare.addEventListener("input", () => { $("#preposition-share-value").textContent = prepShare.value + " %"; });

  // Whole number of a number input within its min/max, or null when empty, not whole or out of range.
  function intIn(input) {
    const v = input.value.trim();
    if (!/^\d+$/.test(v)) return null;
    const n = Number(v);
    return n >= Number(input.min) && n <= Number(input.max) ? n : null;
  }

  function updateRetryExample() {
    const after = $("#retry-after");
    const streakInput = $("#retry-streak");
    const x = intIn(after);
    const streak = intIn(streakInput);
    $("#retry-streak-unit").textContent = tn("settings.retry-streak-unit", streak || Number(streakInput.value) || 1);
    const note = $("#retry-example");
    if (x === null) {
      setNote(note, t("settings.retry_after_invalid", { min: after.min, max: after.max }), true);
    } else if (streak === null) {
      setNote(note, t("settings.retry_streak_invalid", { min: streakInput.min, max: streakInput.max }), true);
    } else {
      const word = SAMPLE[target.value][0];
      const until = streak > 1 ? t("settings.retry_until", { n: streak }) : "";
      setNote(note, tn("settings.retry_example", x, { word, until }));
    }
  }
  $("#retry-after").addEventListener("input", updateRetryExample);
  $("#retry-streak").addEventListener("input", updateRetryExample);
  $("#options-count").addEventListener("change", () => renderPreview());

  // ── Card (Karte) ─────────────────────────────────────────

  const spots = $$(".spot");
  radioKeys(spots, (spot) => check(spots, spot));
  check(spots, spots.find((s) => s.dataset.pos === "top-right"));

  const card = $("#preview-card");
  const screen = $("#position-screen");
  const sizes = $$(".segmented [role=radio]");
  // The size shows in the preview card and in the position picker.
  function setSize(button) {
    check(sizes, button);
    card.dataset.size = button.dataset.size;
    screen.dataset.size = button.dataset.size;
  }
  radioKeys(sizes, setSize);
  setSize(sizes.find((b) => b.dataset.size === "m"));

  const optionsBox = $("#preview-options");
  const hint = $("#preview-hint");
  let feedbackTimer;

  function renderPreview() {
    clearTimeout(feedbackTimer);
    card.classList.remove("locked");
    const asked = SAMPLE[target.value];
    const answers = SAMPLE[source.value];
    $("header span", card).textContent = `${target.value.toUpperCase()} → ${source.value.toUpperCase()}`;
    $("#preview-term").textContent = asked[0];
    const count = Number($("#options-count").value);
    const picks = OPTION_ORDER.filter((i) => i < count);
    optionsBox.replaceChildren(...picks.map((index, position) => {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "preview-option";
      button.dataset.correct = String(index === 0);
      const key = document.createElement("span");
      key.className = "key";
      key.textContent = String(position + 1);
      const label = document.createElement("span");
      label.textContent = answers[index];
      button.append(key, label);
      button.addEventListener("click", () => answer(button));
      return button;
    }));
  }

  function answer(chosen) {
    card.classList.add("locked");
    const buttons = $$(".preview-option", optionsBox);
    const right = buttons.find((b) => b.dataset.correct === "true");
    right.classList.add("correct");
    $(".key", right).textContent = "✓";
    const correct = chosen === right;
    if (!correct) {
      chosen.classList.add("wrong");
      $(".key", chosen).textContent = "✗";
    }
    const ms = correct ? 400 : Number($("#wrong-feedback").value);
    setNote(hint, correct
      ? t("settings.preview_correct")
      : t("settings.preview_wrong", { s: (ms / 1000).toLocaleString(i18n.lang) }));
    feedbackTimer = setTimeout(renderPreview, ms + 600);
  }

  // ── Words (Wörter) ───────────────────────────────────────

  const search = $("#word-search");
  function renderWords() {
    const q = search.value.trim().toLowerCase();
    const words = data.words || [];
    const rows = words.filter((w) => !q || [w.target, w.source].some((x) => x.toLowerCase().includes(q)));
    $("#word-rows").replaceChildren(...rows.map((w) => {
      const tr = document.createElement("tr");
      tr.className = "editable";
      tr.tabIndex = 0;
      tr.dataset.focusKey = `word-${w.id}`;
      tr.title = t("settings.row_edit");
      tr.addEventListener("click", () => editTerm(w.id));
      tr.addEventListener("keydown", (e) => { if (e.key === "Enter") editTerm(w.id); });
      const first = document.createElement("td");
      first.textContent = w.target;
      if (w.failed) {
        const badge = document.createElement("span");
        badge.className = "badge";
        badge.textContent = t("settings.badge_failed");
        first.append(badge);
      }
      tr.append(first);
      for (const text of [w.source, posLabel(w.pos)]) {
        const td = document.createElement("td");
        td.textContent = text;
        tr.append(td);
      }
      return tr;
    }));
    const empty = $("#word-empty");
    empty.hidden = rows.length > 0;
    empty.textContent = t("settings.words_none_for", { q: search.value.trim() });
    $("#word-count").textContent = (q ? t("settings.words_filtered", { n: rows.length, total: words.length }) : tn("settings.words_count", words.length))
      + (words.length ? t("settings.words_click") : "");
  }
  search.addEventListener("input", renderWords);

  function renderDecks() {
    const decks = data.decks || [];
    $("#deck-list").replaceChildren(...(decks.length ? decks : [null]).map((d) => {
      const row = document.createElement("div");
      row.className = "row";
      if (!d) {
        const empty = document.createElement("span");
        empty.className = "secondary";
        empty.textContent = t("settings.decks_none");
        row.append(empty);
        return row;
      }
      const stack = document.createElement("span");
      stack.className = "stack";
      const name = document.createElement("span");
      name.textContent = d.name;
      const info = document.createElement("span");
      info.className = "secondary";
      info.textContent = tn("settings.words_count", d.concepts);
      stack.append(name, info);
      const remove = document.createElement("button");
      remove.type = "button";
      remove.textContent = t("settings.deck_remove");
      remove.dataset.focusKey = `deck-${d.id}`;
      remove.setAttribute("aria-label", t("settings.deck_remove_label", { name: d.name }));
      remove.addEventListener("click", () => removeDeck(d));
      row.append(stack, remove);
      return row;
    }));
  }

  // ── Add / edit a term (Begriff) ──────────────────────────
  // Edits the words of the active pair's two languages; other languages stay.

  const termDialog = $("#term-dialog");
  const termStatus = $("#term-status");
  const MY_WORDS = "Meine Wörter"; // mirrors app.MyWordsDeckName
  const POS_OPTIONS = [["", t("pos.unknown")], ...POS.map((p) => [p, posLabel(p)])];
  const TERM_HINT = t("term.hint");
  let editing = null; // the concept being edited; null while adding

  function openTermDialog(concept) {
    editing = concept;
    const s = data.settings;
    // Words with a comma (from a CSV file) are joined with "|", which the server then splits on.
    const words = (lang) => {
      const list = concept && concept.terms[lang] ? concept.terms[lang] : [];
      return list.join(list.some((w) => w.includes(",")) ? " | " : ", ");
    };
    $("#term-title").textContent = concept ? t("term.title_edit") : t("term.title_add");
    $("#term-target-label").textContent = langName(s.target_lang);
    $("#term-source-label").textContent = langName(s.source_lang);
    $("#term-target").value = words(s.target_lang);
    $("#term-source").value = words(s.source_lang);
    const pos = $("#term-pos");
    pos.replaceChildren(...POS_OPTIONS.map(([value, label]) => new Option(label, value)));
    if (concept && concept.pos && !POS_OPTIONS.some(([v]) => v === concept.pos)) pos.add(new Option(concept.pos, concept.pos));
    pos.value = concept ? concept.pos : "";
    $("#term-category").value = concept ? concept.category : "";
    $("#term-categories").replaceChildren(...(data.categories || []).map((c) => {
      const o = document.createElement("option");
      o.value = c;
      return o;
    }));
    $("#term-cefr").value = concept ? concept.cefrLevel : "";
    // A term stays in its deck; new terms go to "Meine Wörter" or a chosen deck.
    const deck = $("#term-deck");
    const names = concept ? [concept.deck] : [...new Set([MY_WORDS, ...(data.decks || []).map((d) => d.name)])];
    deck.replaceChildren(...names.map((n) => new Option(n, n)));
    deck.disabled = !!concept;
    $("#term-delete").hidden = !concept;
    setNote(termStatus, TERM_HINT);
    resetTermLookup();
    showSheet(termDialog);
    $("#term-target").focus();
  }

  // ── Look a term up on verben.de ──────────────────────────
  // The German word of the pair can be looked up (verb, noun or adjective):
  // the dictionary fills in the word with its article, part of speech and
  // level and suggests translations. Only runs when verb_lookup is on.

  const termLookupBtn = $("#term-lookup");
  let termLookupEntry = null; // the last entry found, for "Verb hinzufügen"
  // Counts lookups: a reply that arrives after the dialog was reopened or a
  // newer lookup started is dropped instead of overwriting the fields.
  let termLookupSeq = 0;
  // What the last lookup filled in by itself, so the next lookup may replace
  // it as long as the user has not changed it.
  let termAutoFill = { translation: "", cefr: "" };

  // The term field holding German, or null when the pair has no German.
  function termGermanField() {
    const s = data.settings;
    if (s.target_lang === "de") return $("#term-target");
    if (s.source_lang === "de") return $("#term-source");
    return null;
  }

  function termOtherField() {
    return termGermanField() === $("#term-target") ? $("#term-source") : $("#term-target");
  }

  function resetTermLookup() {
    const field = termGermanField();
    termLookupBtn.hidden = !field;
    if (field) field.after(termLookupBtn);
    termLookupBtn.disabled = false;
    termLookupEntry = null;
    termLookupSeq++;
    termAutoFill = { translation: "", cefr: "" };
    $("#term-hints").hidden = true;
    $("#term-verb-hint").hidden = true;
    $("#term-attribution").hidden = true;
  }

  // The first word of a field: "das Haus, das Heim" → "das Haus". Split like
  // the server and setFirstWord: at "|" when the field has one, else at ",".
  const firstWord = (text) => (text.split(text.includes("|") ? "|" : ",")[0] || "").trim();

  // Puts word first in the field, keeping the other words.
  function setFirstWord(field, word) {
    const sep = field.value.includes("|") ? " | " : ", ";
    const rest = field.value.split(field.value.includes("|") ? "|" : ",").slice(1)
      .map((w) => w.trim()).filter((w) => w && w !== word);
    field.value = [word, ...rest].join(sep);
  }

  // Adds word to the field unless it is there already.
  function addWord(field, word) {
    const sep = field.value.includes("|") ? "|" : ",";
    const words = field.value.split(sep).map((w) => w.trim()).filter(Boolean);
    if (!words.includes(word)) words.push(word);
    field.value = words.join(sep === "|" ? " | " : ", ");
  }

  function showTermHints(entry) {
    const box = $("#term-hints");
    const other = termOtherField();
    // Only the pair's other language: a click adds the word to its field.
    const lang = data.settings.target_lang === "de" ? data.settings.source_lang : data.settings.target_lang;
    const langs = [lang].filter((l) => entry.translations[l]);
    box.replaceChildren(...langs.map((l) => {
      const line = document.createElement("span");
      line.className = "hint-line";
      line.append(`${langName(l)}: `);
      for (const word of entry.translations[l].slice(0, 12)) {
        const chip = document.createElement("button");
        chip.type = "button";
        chip.className = "chip";
        chip.textContent = word;
        chip.addEventListener("click", () => {
          addWord(other, word);
          other.focus();
        });
        line.append(chip);
      }
      return line;
    }));
    box.hidden = langs.length === 0;
  }

  async function lookupTerm() {
    const field = termGermanField();
    if (!field || termLookupBtn.disabled) return;
    const word = firstWord(field.value);
    if (!word) {
      setNote(termStatus, t("term.lookup_need_word"), true);
      field.focus();
      return;
    }
    if (!(data.settings && data.settings.verb_lookup)) {
      setNote(termStatus, t("verb.lookup_off"), true);
      return;
    }
    const seq = ++termLookupSeq;
    termLookupBtn.disabled = true;
    setNote(termStatus, t("verb.searching", { verb: word }));
    try {
      const res = await fetch("/api/words/lookup?word=" + encodeURIComponent(word));
      const json = await res.json().catch(() => ({}));
      // The dialog was reopened, a newer lookup started or the word was
      // changed meanwhile: this reply belongs to another word.
      if (seq !== termLookupSeq) return;
      if (firstWord(field.value) !== word) {
        setNote(termStatus, TERM_HINT);
        return;
      }
      if (!res.ok) {
        const msg = {
          400: t("term.lookup_bad_input"),
          403: t("verb.lookup_off"),
          404: t("term.lookup_unknown", { word }),
        }[res.status] || t("verb.unreachable", { error: json.error || res.statusText });
        setNote(termStatus, msg, true);
        return;
      }
      termLookupEntry = json;
      setFirstWord(field, json.term);
      // The dictionary knows the part of speech and level; a choice made
      // for an existing term is kept.
      if (!editing || !$("#term-pos").value) $("#term-pos").value = json.pos;
      const cefr = $("#term-cefr");
      const cefrAuto = cefr.value === termAutoFill.cefr;
      if (!editing ? (cefrAuto || !cefr.value) : !cefr.value) {
        cefr.value = json.cefrLevel || "";
        termAutoFill.cefr = cefr.value;
      }
      const lang = data.settings.target_lang === "de" ? data.settings.source_lang : data.settings.target_lang;
      const other = termOtherField();
      const suggested = json.translations[lang] || [];
      // An empty field, or the translation an earlier lookup put there.
      const otherAuto = other.value.trim() === "" ||
        (termAutoFill.translation !== "" && other.value === termAutoFill.translation);
      if (otherAuto) {
        other.value = suggested[0] || "";
        termAutoFill.translation = other.value;
      }
      showTermHints(json);
      $("#term-verb-hint").hidden = !(json.pos === "verb" && json.prepositions.length > 0);
      setNote(termStatus, suggested.length
        ? t("term.lookup_found", { word: json.term, pos: posLabel(json.pos) })
        : t("term.lookup_found_no_translation", { word: json.term, pos: posLabel(json.pos), lang: langName(lang) }));
      const source = $("#term-attribution");
      source.textContent = json.attribution;
      source.hidden = false;
    } catch (err) {
      if (seq === termLookupSeq) setNote(termStatus, t("verb.unreachable", { error: err.message }), true);
    } finally {
      if (seq === termLookupSeq) termLookupBtn.disabled = false;
    }
  }

  termLookupBtn.addEventListener("click", lookupTerm);
  // A verb with fixed prepositions belongs in "Verb hinzufügen": one card per
  // preposition. The verb dialog opens with the verb and looks it up again.
  $("#term-verb-open").addEventListener("click", () => {
    const e = termLookupEntry;
    if (!e) return;
    termDialog.close();
    resetVerbDialog();
    verbInput.value = (e.reflexive ? "sich " : "") + e.word;
    showSheet(verbDialog);
    verbInput.focus();
    lookupVerb();
  });

  async function editTerm(id) {
    try {
      openTermDialog(await callAPI("GET", `/api/concepts/${id}`));
    } catch (err) {
      showToast(t("term.load_failed", { error: err.message }));
    }
  }

  async function saveTerm() {
    const s = data.settings;
    const target = $("#term-target").value.trim();
    const sourceText = $("#term-source").value.trim();
    if (!target || !sourceText) {
      setNote(termStatus, t("term.missing", { lang: langName(!target ? s.target_lang : s.source_lang) }), true);
      (!target ? $("#term-target") : $("#term-source")).focus();
      return;
    }
    const body = {
      terms: { [s.target_lang]: target, [s.source_lang]: sourceText },
      pos: $("#term-pos").value,
      category: $("#term-category").value,
      cefrLevel: $("#term-cefr").value,
    };
    if (!editing) body.deck = $("#term-deck").value;
    try {
      const c = editing
        ? await callAPI("PUT", `/api/concepts/${editing.id}`, body)
        : await callAPI("POST", "/api/concepts", body);
      termDialog.close();
      await load();
      const word = c.terms[s.target_lang][0];
      showToast(editing ? t("term.saved", { word }) : t("term.added", { word, deck: c.deck }));
    } catch (err) {
      setNote(termStatus, err.status === 409
        ? t("term.exists", { word: target.split(/[,|]/)[0].trim() })
        : t("common.not_saved", { error: err.message }), true);
    }
  }

  async function deleteTerm() {
    const c = editing;
    const word = c.terms[data.settings.target_lang]?.[0] || t("term.fallback");
    const ok = await confirmSheet(t("term.delete_title", { word }), t("term.delete_text"), t("common.delete"));
    if (!ok) return;
    try {
      await callAPI("DELETE", `/api/concepts/${c.id}`);
      termDialog.close();
      await load();
      showToast(t("term.deleted", { word }));
    } catch (err) {
      setNote(termStatus, t("term.not_deleted", { error: err.message }), true);
    }
  }

  $("#term-add").addEventListener("click", () => openTermDialog(null));
  $("#term-cancel").addEventListener("click", () => termDialog.close());
  $("#term-delete").addEventListener("click", deleteTerm);
  $("#term-form").addEventListener("submit", (e) => { e.preventDefault(); saveTerm(); });

  // CSV/TSV import: the file name (without extension) becomes the deck name.
  const csvInput = $("#csv-file");
  $("#csv-import").addEventListener("click", () => {
    csvInput.value = ""; // lets the same file be chosen again after an error
    csvInput.click();
  });
  csvInput.addEventListener("change", async (e) => {
    e.stopPropagation(); // not a setting
    const file = csvInput.files && csvInput.files[0];
    csvInput.value = "";
    if (!file) return;
    const name = file.name.replace(/\.[^.]+$/, "");
    try {
      const res = await fetch("/api/decks/import?name=" + encodeURIComponent(name), {
        method: "POST", headers: { "Content-Type": "text/csv" }, body: file, // raw bytes: the server checks the encoding
      });
      const json = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(json.error || res.statusText);
      await load();
      const parts = [];
      if (json.created) parts.push(t("csv.created", { n: json.created }));
      if (json.updated) parts.push(t("csv.updated", { n: json.updated }));
      const s = data.settings;
      const missing = [s.target_lang, s.source_lang].filter((l) => !json.languages.includes(l));
      const hint = missing.length
        ? t("csv.missing", { pair: `${langName(s.target_lang)} → ${langName(s.source_lang)}`, columns: missing.join(", ") })
        : "";
      showToast(t("csv.imported", { deck: json.deck, parts: parts.join(", "), hint }));
    } catch (err) {
      showToast(t("csv.failed", { file: file.name, error: err.message }));
    }
  });

  async function removeDeck(d) {
    const ok = await confirmSheet(t("deck.remove_title", { name: d.name }),
      tn("deck.remove_text", d.concepts), t("deck.remove_ok"));
    if (!ok) return;
    try {
      await callAPI("DELETE", `/api/decks/${d.id}`);
      await load();
      showToast(t("deck.removed", { name: d.name }));
    } catch (err) {
      showToast(t("deck.not_removed", { error: err.message }));
    }
  }

  const failedClear = $("#failed-clear");
  failedClear.addEventListener("click", async () => {
    // One row per word and card type: count each word once.
    const n = new Set(data.failed.map((f) => `${f.target}\u0000${f.source}`)).size;
    const pair = `${langName(data.settings.target_lang)} → ${langName(data.settings.source_lang)}`;
    const ok = await confirmSheet(t("failed.clear_title"), tn("failed.clear_text", n, { pair }), t("failed.clear_ok"));
    if (!ok) return;
    try {
      const json = await callAPI("DELETE", "/api/failed");
      await load();
      showToast(tn("failed.cleared", json.removed));
    } catch (err) {
      showToast(t("failed.not_cleared", { error: err.message }));
    }
  });

  // ── Add a verb (Verb hinzufügen) ─────────────────────────
  // One card per preposition, e.g. "warten auf (+Akk.)" → "чекати на".
  // The lookup on verben.de only runs when the user turned on verb_lookup.

  const verbDialog = $("#verb-dialog");
  const verbInput = $("#verb-input");
  const verbStatus = $("#verb-status");
  const verbItemsBox = $("#verb-items");
  const lookupBtn = $("#verb-lookup-btn");
  // German grammar notation, stored in the card text like app.VerbPhrase does.
  const CASE_LABEL = { A: "Akk.", D: "Dat.", G: "Gen." };
  const MY_VERBS = "Meine Verben"; // mirrors app.VerbDeckName
  // items: { prep, case, text, checked }; the first one is the verb on its own.
  let verbItems = [];
  let lastTranslation = null; // translation input that a suggestion chip fills

  // Verbs are German; the translation is the other language of the pair.
  function verbTransLang() {
    const s = data.settings || { target_lang: "de", source_lang: "uk" };
    return s.target_lang === "de" ? s.source_lang : s.source_lang === "de" ? s.target_lang : s.source_lang;
  }

  function parseVerb() {
    const words = verbInput.value.trim().toLowerCase().split(/\s+/).filter(Boolean);
    const reflexive = words.length === 2 && words[0] === "sich";
    return { verb: reflexive ? words[1] : words.join(" "), reflexive };
  }

  // Mirrors app.VerbPhrase in Go.
  function verbPhrase(item) {
    const { verb, reflexive } = parseVerb();
    let s = (reflexive ? "sich " : "") + (verb || "…");
    if (item.prep) s += ` ${item.prep}` + (CASE_LABEL[item.case] ? ` (+${CASE_LABEL[item.case]})` : "");
    return s;
  }

  function renderVerbItems() {
    const lang = langName(verbTransLang());
    $("#verb-lang").textContent = `${langName("de")} → ${lang}`;
    verbItemsBox.replaceChildren(...verbItems.map((item) => {
      const row = document.createElement("div");
      row.className = "row verb-item";
      const label = document.createElement("label");
      const box = document.createElement("input");
      box.type = "checkbox";
      box.checked = item.checked;
      box.addEventListener("change", () => { item.checked = box.checked; });
      const phrase = document.createElement("span");
      phrase.textContent = verbPhrase(item);
      phrase.className = item.prep ? "" : "secondary";
      label.append(box, phrase);
      const text = document.createElement("input");
      text.type = "text";
      text.value = item.text;
      text.placeholder = t("verb.translation_placeholder", { lang });
      text.setAttribute("aria-label", t("verb.translation_label", { phrase: verbPhrase(item) }));
      text.addEventListener("focus", () => { lastTranslation = { item, text, box }; });
      text.addEventListener("input", () => {
        item.text = text.value;
        item.checked = box.checked = text.value.trim() !== "";
      });
      row.append(label, text);
      return row;
    }));
  }

  function resetVerbDialog() {
    verbInput.value = "";
    $("#verb-cefr").value = "";
    $("#verb-prep").value = "";
    verbItems = [{ prep: "", case: "", text: "", checked: false }];
    lastTranslation = null;
    $("#verb-hints").hidden = true;
    $("#verb-source").hidden = true;
    const online = data.settings && data.settings.verb_lookup;
    lookupBtn.disabled = !online;
    setNote(verbStatus, online
      ? t("verb.intro_online")
      : t("verb.intro_offline"));
    renderVerbItems();
  }

  // Suggestions from verben.de; a click puts the word into the last focused
  // translation field (or the first card).
  function showHints(entry) {
    const box = $("#verb-hints");
    const langs = [...new Set([verbTransLang(), "en"])].filter((l) => entry.translations[l]);
    box.replaceChildren(...langs.map((l) => {
      const line = document.createElement("span");
      line.className = "hint-line";
      line.append(`${langName(l)}: `);
      for (const word of entry.translations[l].slice(0, 12)) {
        const chip = document.createElement("button");
        chip.type = "button";
        chip.className = "chip";
        chip.textContent = word;
        chip.addEventListener("click", () => {
          const target = lastTranslation || (() => {
            const rows = $$(".verb-item", verbItemsBox);
            const i = Math.min(1, rows.length - 1);
            return { item: verbItems[i], text: $('input[type="text"]', rows[i]), box: $('input[type="checkbox"]', rows[i]) };
          })();
          const current = target.text.value.trim();
          target.text.value = current ? `${current}, ${word}` : word;
          target.item.text = target.text.value;
          target.item.checked = target.box.checked = true;
          target.text.focus();
        });
        line.append(chip);
      }
      return line;
    }));
    box.hidden = langs.length === 0;
  }

  async function lookupVerb() {
    const input = verbInput.value.trim();
    if (!input || lookupBtn.disabled) return;
    lookupBtn.disabled = true;
    setNote(verbStatus, t("verb.searching", { verb: input }));
    try {
      const res = await fetch("/api/verbs/lookup?verb=" + encodeURIComponent(input));
      const json = await res.json().catch(() => ({}));
      if (!res.ok) {
        const msg = {
          400: t("verb.bad_input"),
          403: t("verb.lookup_off"),
          404: t("verb.unknown", { verb: input }),
        }[res.status] || t("verb.unreachable", { error: json.error || res.statusText });
        setNote(verbStatus, msg, true);
        return;
      }
      if (json.reflexive && !parseVerb().reflexive) verbInput.value = "sich " + json.verb;
      $("#verb-cefr").value = json.cefrLevel || "";
      const keep = verbItems.filter((it) => it.checked || it.text.trim());
      const known = (p, c) => keep.some((it) => it.prep === p && it.case === c);
      verbItems = [
        verbItems[0],
        ...keep.filter((it) => it !== verbItems[0]),
        ...json.prepositions.filter((p) => !known(p.word, p.case))
          .map((p) => ({ prep: p.word, case: p.case, text: "", checked: false })),
      ];
      renderVerbItems();
      showHints(json);
      const n = json.prepositions.length;
      setNote(verbStatus, n
        ? tn("verb.found", n)
        : t("verb.found_none"));
      const source = $("#verb-source");
      source.textContent = json.attribution;
      source.hidden = false;
    } catch (err) {
      setNote(verbStatus, t("verb.unreachable", { error: err.message }), true);
    } finally {
      lookupBtn.disabled = !(data.settings && data.settings.verb_lookup);
    }
  }

  function addOwnPreposition() {
    const prep = $("#verb-prep").value.trim().toLowerCase();
    const kase = $("#verb-case").value;
    if (!prep) return;
    if (/[\s,|]/.test(prep)) {
      setNote(verbStatus, t("verb.prep_one_word"), true);
      return;
    }
    if (!verbItems.some((it) => it.prep === prep && it.case === kase)) {
      verbItems.push({ prep, case: kase, text: "", checked: true });
      renderVerbItems();
    }
    $("#verb-prep").value = "";
    $$('.verb-item input[type="text"]', verbItemsBox).at(-1).focus();
  }

  async function saveVerb() {
    const { verb } = parseVerb();
    if (!verb || verb.includes(" ")) {
      setNote(verbStatus, t("verb.need_infinitive"), true);
      verbInput.focus();
      return;
    }
    const chosen = verbItems.filter((it) => it.checked);
    if (chosen.length === 0) {
      setNote(verbStatus, t("verb.none_checked"), true);
      return;
    }
    const missing = chosen.find((it) => !it.text.trim());
    if (missing) {
      setNote(verbStatus, t("verb.missing_translation", { phrase: verbPhrase(missing) }), true);
      return;
    }
    const lang = verbTransLang();
    const body = {
      verb: verbInput.value.trim(),
      cefrLevel: $("#verb-cefr").value,
      items: chosen.map((it) => ({ preposition: it.prep, case: it.case, translations: { [lang]: it.text } })),
    };
    try {
      const res = await fetch("/api/verbs", {
        method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body),
      });
      const json = await res.json();
      if (!res.ok) throw new Error(json.error || res.statusText);
      verbDialog.close();
      await load();
      const parts = [];
      if (json.created) parts.push(tn("verb.created", json.created));
      if (json.updated) parts.push(t("verb.updated", { n: json.updated }));
      showToast(t("verb.saved", { parts: parts.join(", "), deck: MY_VERBS }));
    } catch (err) {
      setNote(verbStatus, t("common.not_saved", { error: err.message }), true);
    }
  }

  $("#verb-open").addEventListener("click", () => {
    resetVerbDialog();
    showSheet(verbDialog);
    verbInput.focus();
  });
  $("#verb-cancel").addEventListener("click", () => verbDialog.close());
  verbInput.addEventListener("input", () => {
    for (const [i, span] of $$(".verb-item label span", verbItemsBox).entries()) span.textContent = verbPhrase(verbItems[i]);
  });
  // Enter in the verb field looks the verb up; without the lookup it moves on
  // to the first translation instead of saving a half-filled dialog.
  verbInput.addEventListener("keydown", (e) => {
    if (e.key !== "Enter" || e.isComposing) return;
    e.preventDefault();
    if (!lookupBtn.disabled) lookupVerb();
    else if (data.settings && data.settings.verb_lookup) return; // a lookup is running
    else $('.verb-item input[type="text"]', verbItemsBox)?.focus();
  });
  lookupBtn.addEventListener("click", lookupVerb);
  $("#verb-prep-add").addEventListener("click", addOwnPreposition);
  $("#verb-prep").addEventListener("keydown", (e) => {
    if (e.key === "Enter") { e.preventDefault(); addOwnPreposition(); }
  });
  $("#verb-form").addEventListener("submit", (e) => { e.preventDefault(); saveVerb(); });

  // ── Load and save ────────────────────────────────────────

  // Weekday checkboxes are Mo…So; settings use time.Weekday (0 = Sunday).
  const DAY_OF_BOX = [1, 2, 3, 4, 5, 6, 0];
  const SIZE = { s: "small", m: "medium", l: "large" };
  const SIZE_KEY = { small: "s", medium: "m", large: "l" };
  const num = (sel) => Number($(sel).value);
  const checkedOf = (items) => items.find((i) => i.getAttribute("aria-checked") === "true");

  const categoryFilter = $("#category-filter");
  const cefrLevels = $("#cefr-levels");

  function checkedValues(group) {
    return $$('input[type="checkbox"]', group).filter((b) => b.checked).map((b) => b.value);
  }
  function setCheckedValues(group, values) {
    for (const b of $$('input[type="checkbox"]', group)) b.checked = values.includes(b.value);
  }

  // One checkbox per category; a filtered category without terms stays listed so it can be unticked.
  function fillCategories(current) {
    const cats = [...(data.categories || [])];
    for (const c of current || []) if (!cats.includes(c)) cats.push(c);
    categoryFilter.replaceChildren(...cats.map((cat) => {
      const label = document.createElement("label");
      const box = document.createElement("input");
      box.type = "checkbox";
      box.value = cat;
      label.append(box, " " + cat);
      return label;
    }));
    if (!cats.length) {
      const empty = document.createElement("span");
      empty.className = "empty";
      empty.textContent = t("settings.category_none");
      categoryFilter.append(empty);
    }
    setCheckedValues(categoryFilter, current || []);
  }

  function fill(s) {
    target.value = s.target_lang;
    source.value = s.source_lang;
    intervalMin.value = s.interval_min_minutes;
    intervalMax.value = s.interval_max_minutes;
    quietOn.checked = s.quiet_from !== "";
    if (quietOn.checked) { $("#quiet-from").value = s.quiet_from; $("#quiet-to").value = s.quiet_to; }
    days.forEach((d, i) => { d.checked = s.active_weekdays.includes(DAY_OF_BOX[i]); });
    $("#card-timeout").value = s.card_timeout_seconds;
    for (const m of modes) m.checked = m.value === s.modes;
    share.value = s.image_share_percent;
    $("#image-share-value").textContent = share.value + " %";
    fillCategories(s.category_filter);
    setCheckedValues(cefrLevels, s.cefr_levels || []);
    prepShare.value = s.preposition_share_percent;
    $("#preposition-share-value").textContent = prepShare.value + " %";
    $("#options-count").value = String(s.options_count);
    $("#new-per-day").value = s.new_per_day;
    $("#retry-after").value = s.retry_after;
    $("#retry-streak").value = s.retry_streak_to_clear;
    check(spots, spots.find((b) => b.dataset.pos === s.card_position) || spots[1]);
    setSize(sizes.find((b) => b.dataset.size === SIZE_KEY[s.card_size]) || sizes[1]);
    $("#wrong-feedback").value = String(s.wrong_feedback_ms);
    $("#card-sound").checked = s.card_sound;
    $("#autostart").checked = s.autostart;
    $("#hide-on-blur").checked = s.hide_on_blur;
    $("#update-check").checked = s.update_check;
    $("#verb-lookup").checked = s.verb_lookup;
    $("#dev-mode").checked = s.dev_mode;
    $("#steal-focus").checked = s.card_steal_focus;
    $("#steal-focus-row").hidden = !s.dev_mode;
    $("#log-level").value = s.log_level;
  }

  function collect() {
    return {
      ...data.settings, // keeps keys without a control (theme)
      target_lang: target.value,
      source_lang: source.value,
      interval_min_minutes: num("#interval-min"),
      interval_max_minutes: num("#interval-max"),
      quiet_from: quietOn.checked ? $("#quiet-from").value : "",
      quiet_to: quietOn.checked ? $("#quiet-to").value : "",
      active_weekdays: DAY_OF_BOX.filter((_, i) => days[i].checked).sort((a, b) => a - b),
      card_timeout_seconds: num("#card-timeout"),
      modes: modes.find((m) => m.checked).value,
      image_share_percent: num("#image-share"),
      category_filter: checkedValues(categoryFilter),
      cefr_levels: checkedValues(cefrLevels),
      preposition_share_percent: num("#preposition-share"),
      options_count: num("#options-count"),
      new_per_day: num("#new-per-day"),
      retry_after: num("#retry-after"),
      retry_streak_to_clear: num("#retry-streak"),
      card_position: checkedOf(spots).dataset.pos,
      card_size: SIZE[checkedOf(sizes).dataset.size],
      wrong_feedback_ms: num("#wrong-feedback"),
      card_sound: $("#card-sound").checked,
      autostart: $("#autostart").checked,
      hide_on_blur: $("#hide-on-blur").checked,
      update_check: $("#update-check").checked,
      verb_lookup: $("#verb-lookup").checked,
      card_steal_focus: $("#steal-focus").checked,
      dev_mode: $("#dev-mode").checked,
      log_level: $("#log-level").value,
    };
  }

  // ── Statistics (Statistik) ───────────────────────────────

  function dayLabel(key) {
    const [y, m, d] = key.split("-").map(Number);
    return t("stats.day_label", { weekday: t("weekday." + new Date(y, m - 1, d).getDay()), d, m });
  }
  const dayCount = (n) => tn("stats.days", n);

  // Stacked bars per day: correct at the baseline, wrong on top, 2px apart.
  function renderStats() {
    const st = data.stats || { days: [], streak: 0, bestStreak: 0 };
    const days = st.days || [];
    $("#stat-streak").textContent = dayCount(st.streak);
    $("#stat-best").textContent = dayCount(st.bestStreak);

    const max = Math.max(1, ...days.map((d) => d.correct + d.wrong));
    const correct = days.reduce((n, d) => n + d.correct, 0);
    const wrong = days.reduce((n, d) => n + d.wrong, 0);
    const chart = $("#day-chart");
    chart.setAttribute("aria-label", t("stats.chart_label", { days: days.length, correct, wrong }));
    const maxLabel = document.createElement("span");
    maxLabel.className = "chart-max";
    maxLabel.textContent = tn("stats.cards", max);
    chart.replaceChildren(maxLabel, ...days.map((d) => {
      const col = document.createElement("div");
      col.className = "chart-col";
      for (const [kind, n] of [["wrong", d.wrong], ["correct", d.correct]]) {
        if (!n) continue;
        const bar = document.createElement("div");
        bar.className = "chart-bar " + kind;
        bar.style.height = `calc((100% - 2px) * ${n / max})`;
        col.append(bar);
      }
      col.addEventListener("mouseenter", () => showTip(col, d));
      col.addEventListener("mouseleave", () => { $("#chart-tip").hidden = true; });
      return col;
    }));
    let axis = $(".chart-axis");
    if (!axis) {
      axis = document.createElement("div");
      axis.className = "chart-axis";
      axis.setAttribute("aria-hidden", "true");
      chart.after(axis);
    }
    axis.replaceChildren(...days.map((d, i) => {
      const span = document.createElement("span");
      span.textContent = i === days.length - 1 ? t("stats.today") : String(Number(d.day.slice(8)));
      return span;
    }));
    $("#day-empty").hidden = correct + wrong > 0;
    $("#day-rows").replaceChildren(...days.slice().reverse().map((d) => {
      const tr = document.createElement("tr");
      for (const text of [dayLabel(d.day), d.correct, d.wrong]) {
        const td = document.createElement("td");
        td.textContent = String(text);
        tr.append(td);
      }
      return tr;
    }));
  }

  function showTip(col, d) {
    const tip = $("#chart-tip");
    tip.textContent = t("stats.tip", { day: dayLabel(d.day), correct: d.correct, wrong: d.wrong });
    tip.hidden = false;
    const group = col.closest(".chart-group");
    const center = col.getBoundingClientRect().left - group.getBoundingClientRect().left + col.offsetWidth / 2;
    const left = Math.min(Math.max(center - tip.offsetWidth / 2, 4), group.clientWidth - tip.offsetWidth - 4);
    tip.style.left = `${left}px`;
    tip.style.top = `${$("#day-chart").offsetTop + 4}px`;
  }

  // Shows what the database holds for the saved language pair.
  function render() {
    const sum = data.summary;
    $("#app-version").textContent = data.version || "–";
    $("#db-path").textContent = data.dbPath || "–";
    $("#deck-info").textContent = t("settings.deck_info", { total: sum.Concepts, ready: sum.Ready });
    renderDecks();
    $("#col-target").textContent = langName(data.settings.target_lang);
    $("#col-source").textContent = langName(data.settings.source_lang);
    $("#failed-list").replaceChildren(...(data.failed.length ? data.failed : [null]).map((f) => {
      const row = document.createElement("div");
      row.className = "row";
      const word = document.createElement("span");
      const due = document.createElement("span");
      due.className = "secondary";
      if (f) {
        word.textContent = `${f.target} → ${f.source}`;
        due.textContent = f.dueIn > 0 ? tn("failed.due", f.dueIn) : t("failed.due_now");
      } else {
        word.textContent = t("failed.empty");
      }
      row.append(word, due);
      return row;
    }));
    failedClear.disabled = data.failed.length === 0;
    const n = data.calendarEvents || 0;
    $("#calendar-info").textContent = n === 0
      ? t("calendar.none")
      : tn("calendar.events", n);
    const pct = sum.Correct + sum.Wrong ? Math.round(100 * sum.Correct / (sum.Correct + sum.Wrong)) : 0;
    $("#stat-pair").textContent = `${langName(data.settings.target_lang)} → ${langName(data.settings.source_lang)}`;
    $("#stat-answered").textContent = tn("stats.cards", sum.Answered);
    $("#stat-correct").textContent = `${sum.Correct} (${pct} %)`;
    $("#stat-wrong").textContent = String(sum.Wrong);
    $("#stat-failed").textContent = tn("stats.words", sum.Failed);
    renderStats();
    updatePair();
    renderWords();
  }

  async function request(method, body) {
    const res = await fetch("/api/settings", {
      method, headers: { "Content-Type": "application/json" }, body: body && JSON.stringify(body),
    });
    const json = await res.json();
    if (!res.ok) throw new Error(json.error || res.statusText);
    return json;
  }

  async function load() {
    try {
      data = await request("GET");
      fill(data.settings);
      refreshControls();
      render();
      restoreFocus();
    } catch (err) {
      showToast(t("settings.load_failed", { error: err.message }));
    }
  }

  // Saves shortly after the last change; invalid input is shown, not saved.
  let saveTimer;
  function save() {
    clearTimeout(saveTimer);
    saveTimer = setTimeout(async () => {
      if (!data.settings || $$("main .footnote.is-warning").length) return;
      const next = collect();
      if (JSON.stringify(next) === JSON.stringify(data.settings)) return; // e.g. the same size clicked again
      try {
        data = await request("PUT", next);
        render();
        showSaved();
      } catch (err) {
        showToast(t("common.not_saved", { error: err.message }));
      }
    }, 300);
  }
  $("#dev-mode").addEventListener("change", () => {
    $("#steal-focus-row").hidden = !$("#dev-mode").checked;
  });
  $("main").addEventListener("change", save);
  // Number inputs take whole numbers ≥ 0 only: typed or pasted text with anything but digits is refused
  // (WebKit otherwise lets letters and "-" into a number field).
  $("main").addEventListener("beforeinput", (e) => {
    if (e.target.type !== "number" || !e.inputType.startsWith("insert")) return;
    const text = e.data ?? (e.dataTransfer && e.dataTransfer.getData("text/plain")) ?? "";
    if (/\D/.test(text)) e.preventDefault();
  });
  // Time and number inputs may only fire "input" while focused (spinner, time picker).
  $("main").addEventListener("input", (e) => {
    if (["time", "number", "range"].includes(e.target.type)) save();
  });
  for (const b of [...spots, ...sizes, $("#swap-langs")]) b.addEventListener("click", save);

  const calendarInput = $("#calendar-file");
  // Clearing on click lets the same file be chosen again after an error and
  // after a cancelled dialog (WebKit only fires change when the value differs).
  calendarInput.addEventListener("click", () => { calendarInput.value = ""; });
  calendarInput.addEventListener("change", async (e) => {
    e.stopPropagation();
    const input = e.currentTarget;
    const file = input.files && input.files[0];
    input.value = "";
    if (!file) return;
    try {
      const res = await fetch("/api/calendar/import", {
        method: "POST", headers: { "Content-Type": "text/calendar" }, body: await file.text(),
      });
      const json = await res.json();
      if (!res.ok) throw new Error(json.error || res.statusText);
      await load();
      showToast(json.events ? tn("calendar.imported", json.events) : t("calendar.cleared"));
    } catch (err) {
      showToast(t("calendar.failed", { error: err.message }));
    }
  });

  for (const button of $$("[data-action]")) {
    if (button.dataset.action === "check-updates") continue;
    button.addEventListener("click", async () => {
      const res = await fetch("/api/action/" + button.dataset.action, { method: "POST" });
      if (!res.ok) showToast((await res.json()).error);
    });
  }

  // The app shows the native save panel; the webview cannot download files.
  const backupBtn = $("#backup-export");
  backupBtn.addEventListener("click", async () => {
    backupBtn.disabled = true;
    try {
      const json = await callAPI("POST", "/api/action/export-backup");
      if (json && json.path) showToast(t("backup.saved", { path: json.path }));
    } catch (err) {
      showToast(t("backup.failed", { error: err.message }));
    } finally {
      backupBtn.disabled = false;
    }
  });

  const updateBtn = $('[data-action="check-updates"]');
  const updateStatus = $("#update-status");
  function setUpdateStatus(text, kind = "") {
    updateStatus.textContent = text;
    updateStatus.dataset.kind = kind;
  }
  // The update itself is installed by the app (dialog or menu). While an
  // update is pending or being installed, the window polls "update-status"
  // so it says "wird geladen …" instead of still showing it as available.
  const UPDATE_POLL_MS = 1500;
  const updateBusy = (status) => status === "downloading" || status === "installing";
  let checkingUpdates = false;
  let updatePoll = 0;
  function showUpdate(json) {
    const vars = { version: json.version, current: json.current };
    switch (json.status) {
      case "update": setUpdateStatus(t("updates.available", vars), "ok"); break;
      case "downloading": setUpdateStatus(t("updates.downloading", vars)); break;
      case "installing": setUpdateStatus(t("updates.installing", vars)); break;
      case "current": setUpdateStatus(t("updates.current", vars), "ok"); break;
      default: return; // "idle": nothing to say before the first check
    }
    updateBtn.disabled = updateBusy(json.status);
  }
  function scheduleUpdatePoll(status) {
    clearTimeout(updatePoll);
    if (status === "update" || updateBusy(status)) updatePoll = setTimeout(pollUpdate, UPDATE_POLL_MS);
  }
  async function pollUpdate() {
    if (checkingUpdates) return; // the check reschedules when it is done
    try {
      const json = await callAPI("POST", "/api/action/update-status");
      if (checkingUpdates || !json) return;
      showUpdate(json);
      scheduleUpdatePoll(json.status);
    } catch {
      // The app may be quitting to relaunch after the install: stop polling.
    }
  }
  updateBtn.addEventListener("click", async () => {
    checkingUpdates = true;
    clearTimeout(updatePoll);
    updateBtn.disabled = true;
    updateBtn.textContent = t("updates.searching_button");
    setUpdateStatus(t("updates.searching"));
    const ctrl = new AbortController();
    const timer = setTimeout(() => ctrl.abort(), 35000); // server times out after 30 s
    let status = "";
    try {
      const res = await fetch("/api/action/check-updates", { method: "POST", signal: ctrl.signal });
      const json = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(json.error || res.statusText);
      status = json.status;
      showUpdate(json);
    } catch (err) {
      setUpdateStatus(err.name === "AbortError"
        ? t("updates.timeout")
        : t("updates.failed", { error: err.message }), "error");
    } finally {
      clearTimeout(timer);
      checkingUpdates = false;
      updateBtn.disabled = updateBusy(status);
      updateBtn.textContent = t("settings.check-updates");
      scheduleUpdatePoll(status);
    }
  });

  function refreshControls() {
    updateInterval();
    updateQuiet();
    updateDays();
    updateModes();
    updateRetryExample();
    renderPreview();
  }

  // ── Start ────────────────────────────────────────────────

  updatePair();
  refreshControls();
  renderWords();
  load();
  pollUpdate(); // an update found by the automatic check or being installed

  let initial = location.hash.slice(1);
  if (!tabs.some((t) => t.dataset.pane === initial)) {
    try { initial = localStorage.getItem(STORAGE_KEY) || ""; } catch { initial = ""; }
  }
  selectPane(initial);
})();
