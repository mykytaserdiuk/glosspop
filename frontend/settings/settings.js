// GlossPop settings window. Values come from GET /api/settings; every change
// is saved at once with PUT /api/settings (the whole settings object). The
// last viewed pane is kept in localStorage: macOS settings windows reopen on
// the most recently used pane.
(() => {
  "use strict";

  const $ = (sel, root = document) => root.querySelector(sel);
  const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

  // ── Data ─────────────────────────────────────────────────

  const LANGS = [
    ["de", "Deutsch"], ["en", "Englisch"], ["uk", "Ukrainisch"],
    ["pl", "Polnisch"], ["fr", "Französisch"], ["es", "Spanisch"],
  ];
  const langName = (code) => LANGS.find(([c]) => c === code)[1];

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

  const POS_LABEL = { noun: "Substantiv", verb: "Verb", adj: "Adjektiv" };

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
    $("#saved-text").textContent = "Änderungen gespeichert";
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

  // Asks before a destructive action; resolves to true for the OK button.
  // The Wails webview has no window.confirm(). Esc cancels.
  const confirmDialog = $("#confirm-dialog");
  function confirmSheet(title, text, okLabel) {
    $("#confirm-title").textContent = title;
    $("#confirm-text").textContent = text;
    $("#confirm-ok").textContent = okLabel;
    confirmDialog.returnValue = "";
    confirmDialog.showModal();
    $("#confirm-cancel").focus();
    return new Promise((resolve) => {
      confirmDialog.addEventListener("close", () => resolve(confirmDialog.returnValue === "ok"), { once: true });
    });
  }

  for (const button of $$("[data-mock]")) {
    button.addEventListener("click", () => showToast("Noch nicht verfügbar – " + button.dataset.mock));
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
    for (const [code, name] of LANGS) select.add(new Option(name, code));
  }
  target.value = "de";
  source.value = "uk";

  function updatePair() {
    const info = $("#pair-info");
    if (target.value === source.value) {
      setNote(info, "Lern- und Übersetzungssprache müssen sich unterscheiden.", true);
      return;
    }
    // Counts for every pair come with the settings, so the hint is right
    // while choosing, before the change is saved.
    const pair = `${langName(target.value)} → ${langName(source.value)}`;
    const n = (data.pairCounts || {})[`${target.value}:${source.value}`] || 0;
    if (!data.settings) setNote(info, "");
    else setNote(info, n > 0
      ? `${n} Begriffe sind für ${pair} verfügbar.`
      : `Für ${pair} gibt es noch keine Begriffe. Importiere unter „Wörter“ ein Deck mit beiden Sprachen oder füge Begriffe hinzu.`);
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
      setNote(intervalInfo, "Der zweite Wert muss mindestens so groß sein wie der erste.", true);
    } else if (lo === hi) {
      setNote(intervalInfo, `Genau alle ${lo} Minuten erscheint eine Karte.`);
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
    if (n === 0) setNote(info, "Wähle mindestens einen Tag, sonst erscheinen keine Karten.", true);
    else if (n === 7) setNote(info, "Karten erscheinen an allen Tagen.");
    else setNote(info, `Karten erscheinen an ${n} von 7 Tagen.`);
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

  function updateRetryExample() {
    const x = Math.max(1, Number($("#retry-after").value) || 1);
    const streak = Number($("#retry-streak").value);
    const word = SAMPLE[target.value][0];
    const cards = x === 1 ? "Karte" : "Karten";
    const until = streak > 1 ? `, bis du es ${streak}-mal hintereinander richtig beantwortest` : "";
    setNote($("#retry-example"),
      `Beispiel: Du antwortest bei „${word}“ falsch. Nach ${x} weiteren beantworteten ${cards} kommt es wieder${until}.`);
  }
  $("#retry-after").addEventListener("input", updateRetryExample);
  $("#retry-streak").addEventListener("change", updateRetryExample);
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
      ? "Richtig – die Karte verschwindet nach einem kurzen Aufleuchten."
      : `Falsch – die richtige Antwort bleibt ${ms / 1000} s sichtbar, dann verschwindet die Karte. Das Wort kommt in die Fehlerliste.`);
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
      tr.title = "Zum Bearbeiten klicken";
      tr.addEventListener("click", () => editTerm(w.id));
      tr.addEventListener("keydown", (e) => { if (e.key === "Enter") editTerm(w.id); });
      const first = document.createElement("td");
      first.textContent = w.target;
      if (w.failed) {
        const badge = document.createElement("span");
        badge.className = "badge";
        badge.textContent = "Fehlerliste";
        first.append(badge);
      }
      tr.append(first);
      for (const text of [w.source, POS_LABEL[w.pos] || w.pos]) {
        const td = document.createElement("td");
        td.textContent = text;
        tr.append(td);
      }
      return tr;
    }));
    const empty = $("#word-empty");
    empty.hidden = rows.length > 0;
    empty.textContent = `Keine Begriffe für „${search.value.trim()}“.`;
    $("#word-count").textContent = (q ? `${rows.length} von ${words.length} Begriffen` : `${words.length} Begriffe`)
      + (words.length ? " · Klicke auf einen Begriff, um ihn zu bearbeiten." : "");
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
        empty.textContent = "Keine Decks. Importiere eine CSV-Datei oder füge Begriffe hinzu.";
        row.append(empty);
        return row;
      }
      const stack = document.createElement("span");
      stack.className = "stack";
      const name = document.createElement("span");
      name.textContent = d.name;
      const info = document.createElement("span");
      info.className = "secondary";
      info.textContent = d.concepts === 1 ? "1 Begriff" : `${d.concepts} Begriffe`;
      stack.append(name, info);
      const remove = document.createElement("button");
      remove.type = "button";
      remove.textContent = "Entfernen …";
      remove.setAttribute("aria-label", `Deck „${d.name}“ entfernen`);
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
  const POS_OPTIONS = [["", "Unbekannt"], ["noun", "Substantiv"], ["verb", "Verb"], ["adj", "Adjektiv"], ["adv", "Adverb"], ["phrase", "Wendung"]];
  const TERM_HINT = "Mehrere Wörter mit Komma trennen (oder mit |, wenn ein Wort ein Komma enthält). Das erste ist das Hauptwort, die anderen zählen auch als richtig.";
  let editing = null; // the concept being edited; null while adding

  function openTermDialog(concept) {
    editing = concept;
    const s = data.settings;
    // Words with a comma (from a CSV file) are joined with "|", which the server then splits on.
    const words = (lang) => {
      const list = concept && concept.terms[lang] ? concept.terms[lang] : [];
      return list.join(list.some((w) => w.includes(",")) ? " | " : ", ");
    };
    $("#term-title").textContent = concept ? "Begriff bearbeiten" : "Begriff hinzufügen";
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
    termDialog.showModal();
    $("#term-target").focus();
  }

  async function editTerm(id) {
    try {
      openTermDialog(await callAPI("GET", `/api/concepts/${id}`));
    } catch (err) {
      showToast("Begriff konnte nicht geladen werden: " + err.message);
    }
  }

  async function saveTerm() {
    const s = data.settings;
    const target = $("#term-target").value.trim();
    const sourceText = $("#term-source").value.trim();
    if (!target || !sourceText) {
      setNote(termStatus, `Trage ${!target ? langName(s.target_lang) : langName(s.source_lang)} ein.`, true);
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
      showToast(editing ? `„${word}“ gespeichert` : `„${word}“ zum Deck „${c.deck}“ hinzugefügt`);
    } catch (err) {
      setNote(termStatus, err.status === 409
        ? `„${target.split(/[,|]/)[0].trim()}“ gibt es in diesem Deck schon.`
        : "Nicht gespeichert: " + err.message, true);
    }
  }

  async function deleteTerm() {
    const c = editing;
    const word = c.terms[data.settings.target_lang]?.[0] || "Begriff";
    const ok = await confirmSheet(`„${word}“ löschen?`,
      "Der Begriff wird in allen Sprachen mit seinem Lernfortschritt gelöscht. Das lässt sich nicht rückgängig machen.", "Löschen");
    if (!ok) return;
    try {
      await callAPI("DELETE", `/api/concepts/${c.id}`);
      termDialog.close();
      await load();
      showToast(`„${word}“ gelöscht`);
    } catch (err) {
      setNote(termStatus, "Nicht gelöscht: " + err.message, true);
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
      if (json.created) parts.push(`${json.created} neu`);
      if (json.updated) parts.push(`${json.updated} aktualisiert`);
      const s = data.settings;
      const missing = [s.target_lang, s.source_lang].filter((l) => !json.languages.includes(l));
      const hint = missing.length
        ? ` – für ${langName(s.target_lang)} → ${langName(s.source_lang)} fehlt die Spalte ${missing.join(", ")}`
        : "";
      showToast(`Deck „${json.deck}“ importiert: ${parts.join(", ")}${hint}`);
    } catch (err) {
      showToast(`„${file.name}“ nicht importiert: ${err.message}`);
    }
  });

  async function removeDeck(d) {
    const words = d.concepts === 1 ? "Sein Begriff wird" : `Seine ${d.concepts} Begriffe werden`;
    const ok = await confirmSheet(`Deck „${d.name}“ entfernen?`,
      `${words} mit dem Lernfortschritt gelöscht. Das lässt sich nicht rückgängig machen.`, "Entfernen");
    if (!ok) return;
    try {
      await callAPI("DELETE", `/api/decks/${d.id}`);
      await load();
      showToast(`Deck „${d.name}“ entfernt`);
    } catch (err) {
      showToast("Deck nicht entfernt: " + err.message);
    }
  }

  const failedClear = $("#failed-clear");
  failedClear.addEventListener("click", async () => {
    // One row per word and card type: count each word once.
    const n = new Set(data.failed.map((f) => `${f.target}\u0000${f.source}`)).size;
    const pair = `${langName(data.settings.target_lang)} → ${langName(data.settings.source_lang)}`;
    const words = n === 1 ? "1 Wort wird" : `${n} Wörter werden`;
    const ok = await confirmSheet("Fehlerliste leeren?",
      `${words} aus der Fehlerliste für ${pair} entfernt. Dein Lernfortschritt bleibt erhalten.`, "Leeren");
    if (!ok) return;
    try {
      const json = await callAPI("DELETE", "/api/failed");
      await load();
      showToast(json.removed === 1 ? "1 Wort aus der Fehlerliste entfernt" : `${json.removed} Wörter aus der Fehlerliste entfernt`);
    } catch (err) {
      showToast("Fehlerliste nicht geleert: " + err.message);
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
  const CASE_LABEL = { A: "Akk.", D: "Dat.", G: "Gen." };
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
    $("#verb-lang").textContent = `Deutsch → ${lang}`;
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
      text.placeholder = `Übersetzung (${lang})`;
      text.setAttribute("aria-label", `Übersetzung von ${verbPhrase(item)}`);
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
      ? "Gib ein Verb ein und schlage Präpositionen und Übersetzungen auf verben.de nach – oder füge Präpositionen selbst hinzu."
      : "Online-Nachschlagen ist aus (System → Wörterbuch). Präpositionen und Übersetzungen kannst du selbst eintragen.");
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
      line.append(`${LANGS.find(([c]) => c === l)?.[1] || l}: `);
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
    setNote(verbStatus, `Suche „${input}“ auf verben.de …`);
    try {
      const res = await fetch("/api/verbs/lookup?verb=" + encodeURIComponent(input));
      const json = await res.json().catch(() => ({}));
      if (!res.ok) {
        const msg = {
          400: "Bitte nur ein Verb im Infinitiv eingeben, z. B. „warten“ oder „sich freuen“.",
          403: "Online-Nachschlagen ist aus (System → Wörterbuch).",
          404: `verben.de kennt „${input}“ nicht. Präpositionen kannst du selbst hinzufügen.`,
        }[res.status] || "verben.de ist nicht erreichbar: " + (json.error || res.statusText);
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
        ? `${n} Präposition${n === 1 ? "" : "en"} gefunden. Trage die Übersetzungen ein – angehakte Zeilen werden zu Karten.`
        : "Keine festen Präpositionen gefunden. Du kannst das Verb allein speichern oder Präpositionen selbst hinzufügen.");
      const source = $("#verb-source");
      source.textContent = json.attribution;
      source.hidden = false;
    } catch (err) {
      setNote(verbStatus, "verben.de ist nicht erreichbar: " + err.message, true);
    } finally {
      lookupBtn.disabled = !(data.settings && data.settings.verb_lookup);
    }
  }

  function addOwnPreposition() {
    const prep = $("#verb-prep").value.trim().toLowerCase();
    const kase = $("#verb-case").value;
    if (!prep) return;
    if (/[\s,|]/.test(prep)) {
      setNote(verbStatus, "Die Präposition muss ein einzelnes Wort sein.", true);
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
      setNote(verbStatus, "Bitte ein Verb im Infinitiv eingeben, z. B. „warten“ oder „sich freuen“.", true);
      verbInput.focus();
      return;
    }
    const chosen = verbItems.filter((it) => it.checked);
    if (chosen.length === 0) {
      setNote(verbStatus, "Hake mindestens eine Karte an und trage ihre Übersetzung ein.", true);
      return;
    }
    const missing = chosen.find((it) => !it.text.trim());
    if (missing) {
      setNote(verbStatus, `Für „${verbPhrase(missing)}“ fehlt die Übersetzung.`, true);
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
      if (json.created) parts.push(`${json.created} ${json.created === 1 ? "Karte" : "Karten"} hinzugefügt`);
      if (json.updated) parts.push(`${json.updated} aktualisiert`);
      showToast(parts.join(", ") + ` (Deck „Meine Verben“)`);
    } catch (err) {
      setNote(verbStatus, "Nicht gespeichert: " + err.message, true);
    }
  }

  $("#verb-open").addEventListener("click", () => {
    resetVerbDialog();
    verbDialog.showModal();
    verbInput.focus();
  });
  $("#verb-cancel").addEventListener("click", () => verbDialog.close());
  verbInput.addEventListener("input", () => {
    for (const [i, span] of $$(".verb-item label span", verbItemsBox).entries()) span.textContent = verbPhrase(verbItems[i]);
  });
  verbInput.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && !lookupBtn.disabled) { e.preventDefault(); lookupVerb(); }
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

  function selectedValues(sel) {
    return Array.from(sel.selectedOptions).map((o) => o.value);
  }
  function setSelectedValues(sel, values) {
    for (const o of sel.options) o.selected = values.includes(o.value);
  }

  function fillCategories(current) {
    const cats = data.categories || [];
    categoryFilter.replaceChildren();
    for (const cat of cats) categoryFilter.add(new Option(cat, cat));
    for (const c of current || []) {
      if (!cats.includes(c)) categoryFilter.add(new Option(c, c));
    }
    setSelectedValues(categoryFilter, current || []);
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
    setSelectedValues(cefrLevels, s.cefr_levels || []);
    $("#options-count").value = String(s.options_count);
    $("#new-per-day").value = s.new_per_day;
    $("#retry-after").value = s.retry_after;
    $("#retry-streak").value = String(Math.min(s.retry_streak_to_clear, 3));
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
      category_filter: selectedValues(categoryFilter),
      cefr_levels: selectedValues(cefrLevels),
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

  const WEEKDAY = ["So", "Mo", "Di", "Mi", "Do", "Fr", "Sa"];
  function dayLabel(key) {
    const [y, m, d] = key.split("-").map(Number);
    return `${WEEKDAY[new Date(y, m - 1, d).getDay()]}, ${d}.${m}.`;
  }
  const dayCount = (n) => (n === 1 ? "1 Tag" : `${n} Tage`);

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
    chart.setAttribute("aria-label", `Letzte ${days.length} Tage: ${correct} richtig, ${wrong} falsch`);
    const maxLabel = document.createElement("span");
    maxLabel.className = "chart-max";
    maxLabel.textContent = `${max} Karten`;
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
      span.textContent = i === days.length - 1 ? "Heute" : String(Number(d.day.slice(8)));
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
    tip.textContent = `${dayLabel(d.day)}: ${d.correct} richtig, ${d.wrong} falsch`;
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
    $("#deck-info").textContent = `${sum.Concepts} Begriffe insgesamt, ${sum.Ready} für dieses Sprachpaar`;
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
        due.textContent = f.dueIn > 0 ? `fällig in ${f.dueIn} Karten` : "fällig";
      } else {
        word.textContent = "Keine Wörter in der Fehlerliste.";
      }
      row.append(word, due);
      return row;
    }));
    failedClear.disabled = data.failed.length === 0;
    const n = data.calendarEvents || 0;
    $("#calendar-info").textContent = n === 0
      ? "Keine Termine importiert. Belegte Zeiten aus dem Kalender werden für Karten übersprungen."
      : `${n} belegte Zeitfenster aus dem Kalender; während Terminen erscheinen keine Karten.`;
    const pct = sum.Correct + sum.Wrong ? Math.round(100 * sum.Correct / (sum.Correct + sum.Wrong)) : 0;
    $("#stat-pair").textContent = `${langName(data.settings.target_lang)} → ${langName(data.settings.source_lang)}`;
    $("#stat-answered").textContent = `${sum.Answered} Karten`;
    $("#stat-correct").textContent = `${sum.Correct} (${pct} %)`;
    $("#stat-wrong").textContent = String(sum.Wrong);
    $("#stat-failed").textContent = `${sum.Failed} Wörter`;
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
    } catch (err) {
      showToast("Einstellungen konnten nicht geladen werden: " + err.message);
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
        showToast("Nicht gespeichert: " + err.message);
      }
    }, 300);
  }
  $("#dev-mode").addEventListener("change", () => {
    $("#steal-focus-row").hidden = !$("#dev-mode").checked;
  });
  $("main").addEventListener("change", save);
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
      showToast(json.events ? `${json.events} Termine importiert` : "Kalender geleert");
    } catch (err) {
      showToast("Kalender konnte nicht importiert werden: " + err.message);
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
      if (json && json.path) showToast("Sicherung gespeichert: " + json.path);
    } catch (err) {
      showToast("Sicherung fehlgeschlagen: " + err.message);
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
  updateBtn.addEventListener("click", async () => {
    updateBtn.disabled = true;
    updateBtn.textContent = "Suche läuft …";
    setUpdateStatus("Suche nach Updates …");
    const ctrl = new AbortController();
    const timer = setTimeout(() => ctrl.abort(), 35000); // server times out after 30 s
    try {
      const res = await fetch("/api/action/check-updates", { method: "POST", signal: ctrl.signal });
      const json = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(json.error || res.statusText);
      if (json.status === "update") {
        setUpdateStatus(`Update ${json.version} verfügbar (installiert: ${json.current}).`, "ok");
      } else {
        setUpdateStatus(`GlossPop ist aktuell (${json.current}).`, "ok");
      }
    } catch (err) {
      setUpdateStatus(err.name === "AbortError"
        ? "Zeitüberschreitung: GitHub hat nicht rechtzeitig geantwortet."
        : "Suche fehlgeschlagen: " + err.message, "error");
    } finally {
      clearTimeout(timer);
      updateBtn.disabled = false;
      updateBtn.textContent = "Nach Updates suchen …";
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

  let initial = location.hash.slice(1);
  if (!tabs.some((t) => t.dataset.pane === initial)) {
    try { initial = localStorage.getItem(STORAGE_KEY) || ""; } catch { initial = ""; }
  }
  selectPane(initial);
})();
