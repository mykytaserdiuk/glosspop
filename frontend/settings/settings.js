// GlossPop settings mockup: pane switching and a few live interactions.
// Nothing is saved except the last viewed pane (localStorage): macOS settings
// windows reopen on the most recently used pane.
(() => {
  "use strict";

  const $ = (sel, root = document) => root.querySelector(sel);
  const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

  // ── Sample data ──────────────────────────────────────────

  const LANGS = [
    ["de", "Deutsch"], ["en", "Englisch"], ["uk", "Ukrainisch"],
    ["pl", "Polnisch"], ["fr", "Französisch"], ["es", "Spanisch"],
  ];
  const DECK_LANGS = ["de", "uk", "en"]; // languages of the starter deck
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

  // The starter deck (assets/decks/basics.csv), primary words only.
  const WORDS = [
    ["der Hund", "собака", "dog", "noun"], ["die Katze", "кішка", "cat", "noun"],
    ["das Pferd", "кінь", "horse", "noun"], ["der Vogel", "птах", "bird", "noun"],
    ["der Fisch", "риба", "fish", "noun"], ["die Kuh", "корова", "cow", "noun"],
    ["die Maus", "миша", "mouse", "noun"], ["der Schmetterling", "метелик", "butterfly", "noun"],
    ["die Biene", "бджола", "bee", "noun"], ["der Käfer", "жук", "beetle", "noun"],
    ["die Ameise", "мураха", "ant", "noun"], ["das Haus", "будинок", "house", "noun"],
    ["der Tisch", "стіл", "table", "noun"], ["der Stuhl", "стілець", "chair", "noun"],
    ["das Fenster", "вікно", "window", "noun"], ["die Tür", "двері", "door", "noun"],
    ["das Buch", "книга", "book", "noun"], ["der Schlüssel", "ключ", "key", "noun"],
    ["der Apfel", "яблуко", "apple", "noun"], ["das Brot", "хліб", "bread", "noun"],
    ["das Wasser", "вода", "water", "noun"], ["die Milch", "молоко", "milk", "noun"],
    ["der Käse", "сир", "cheese", "noun"], ["das Ei", "яйце", "egg", "noun"],
    ["die Sonne", "сонце", "sun", "noun"], ["der Mond", "місяць", "moon", "noun"],
    ["der Baum", "дерево", "tree", "noun"], ["die Blume", "квітка", "flower", "noun"],
    ["der Regen", "дощ", "rain", "noun"], ["der Schnee", "сніг", "snow", "noun"],
    ["rennen", "бігти", "to run", "verb"], ["gehen", "іти", "to go", "verb"],
    ["schwimmen", "плавати", "to swim", "verb"], ["essen", "їсти", "to eat", "verb"],
    ["trinken", "пити", "to drink", "verb"], ["schlafen", "спати", "to sleep", "verb"],
    ["lesen", "читати", "to read", "verb"], ["schreiben", "писати", "to write", "verb"],
    ["groß", "великий", "big", "adj"], ["klein", "маленький", "small", "adj"],
    ["schnell", "швидкий", "fast", "adj"], ["langsam", "повільний", "slow", "adj"],
    ["warm", "теплий", "warm", "adj"], ["kalt", "холодний", "cold", "adj"],
  ];
  const FAILED = new Set(["der Hund", "die Katze"]);
  const POS_LABEL = { noun: "Substantiv", verb: "Verb", adj: "Adjektiv" };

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
  for (const button of $$("[data-mock]")) {
    button.addEventListener("click", () => showToast("Nur Mockup – " + button.dataset.mock));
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

  // In the Wails prototype the native window title follows the pane.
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

  // ── Sprachen ─────────────────────────────────────────────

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
    const pair = `${langName(target.value)} → ${langName(source.value)}`;
    const available = DECK_LANGS.includes(target.value) && DECK_LANGS.includes(source.value);
    setNote(info, available
      ? `44 Begriffe sind für ${pair} verfügbar.`
      : `Für ${pair} gibt es noch keine Begriffe. Importiere unter „Wörter“ ein Deck mit beiden Sprachen.`);
    renderPreview();
    updateRetryExample();
  }
  target.addEventListener("change", updatePair);
  source.addEventListener("change", updatePair);
  $("#swap-langs").addEventListener("click", () => {
    [target.value, source.value] = [source.value, target.value];
    updatePair();
  });

  // ── Zeitplan ─────────────────────────────────────────────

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

  // ── Lernen ───────────────────────────────────────────────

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

  // ── Karte ────────────────────────────────────────────────

  const spots = $$(".spot");
  radioKeys(spots, (spot) => check(spots, spot));
  check(spots, spots.find((s) => s.dataset.pos === "top-right"));

  const card = $("#preview-card");
  const sizes = $$(".segmented [role=radio]");
  radioKeys(sizes, (button) => {
    check(sizes, button);
    card.dataset.size = button.dataset.size;
  });
  check(sizes, sizes.find((b) => b.dataset.size === "m"));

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

  // ── Wörter ───────────────────────────────────────────────

  const search = $("#word-search");
  function renderWords() {
    const q = search.value.trim().toLowerCase();
    const rows = WORDS.filter((w) => !q || w.slice(0, 3).some((x) => x.toLowerCase().includes(q)));
    $("#word-rows").replaceChildren(...rows.map(([de, uk, en, pos]) => {
      const tr = document.createElement("tr");
      const first = document.createElement("td");
      first.textContent = de;
      if (FAILED.has(de)) {
        const badge = document.createElement("span");
        badge.className = "badge";
        badge.textContent = "Fehlerliste";
        first.append(badge);
      }
      tr.append(first);
      for (const text of [uk, en, POS_LABEL[pos]]) {
        const td = document.createElement("td");
        td.textContent = text;
        tr.append(td);
      }
      return tr;
    }));
    const empty = $("#word-empty");
    empty.hidden = rows.length > 0;
    empty.textContent = `Keine Begriffe für „${search.value.trim()}“.`;
    $("#word-count").textContent = q ? `${rows.length} von ${WORDS.length} Begriffen` : `${WORDS.length} Begriffe`;
  }
  search.addEventListener("input", renderWords);

  // ── Start ────────────────────────────────────────────────

  updatePair();
  updateInterval();
  updateQuiet();
  updateDays();
  updateModes();
  renderWords();

  let initial = location.hash.slice(1);
  if (!tabs.some((t) => t.dataset.pane === initial)) {
    try { initial = localStorage.getItem(STORAGE_KEY) || ""; } catch { initial = ""; }
  }
  selectPane(initial);
})();
