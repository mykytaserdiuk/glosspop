// UI texts for the pages. window.I18N comes from /api/i18n.js, which serves
// frontend/i18n/<lang>.json; load that script first, and this one at the end
// of <body> so the markup exists.
//   i18n.t("key", { name: value }) – text with {name} placeholders filled in
//   i18n.tn("key", n, { … })        – plural: "key.one", "key.other" (CLDR
//                                     categories of the language), {n} is n
//   data-i18n="key"                 – sets the element's text (leaf elements only)
//   data-i18n-html="key"            – sets markup; only for texts with <span> etc.
//                                     from our own language files
//   data-i18n-attr="attr:key;…"     – sets attributes, e.g. aria-label, placeholder
(() => {
  "use strict";
  const strings = window.I18N || {};
  const lang = window.I18N_LANG || "de";
  const plural = new Intl.PluralRules(lang);

  function t(key, params = {}) {
    const s = strings[key];
    if (s === undefined) {
      console.warn("i18n: missing text", key);
      return key;
    }
    return s.replace(/\{(\w+)\}/g, (m, name) => (name in params ? String(params[name]) : m));
  }

  function tn(key, n, params = {}) {
    const k = `${key}.${plural.select(n)}`;
    return t(k in strings ? k : `${key}.other`, { n, ...params });
  }

  function apply(root = document) {
    document.documentElement.lang = lang;
    for (const el of root.querySelectorAll("[data-i18n]")) el.textContent = t(el.dataset.i18n);
    for (const el of root.querySelectorAll("[data-i18n-html]")) el.innerHTML = t(el.dataset.i18nHtml);
    for (const el of root.querySelectorAll("[data-i18n-attr]")) {
      for (const pair of el.dataset.i18nAttr.split(";")) {
        const [attr, key] = pair.split(":").map((s) => s.trim());
        if (attr && key) el.setAttribute(attr, t(key));
      }
    }
  }

  window.i18n = { t, tn, apply, lang };
  apply();
})();
