// Shared .lang loader for popup / options / content script / background.
//
// Language files live in extension/lang/<code>.lang (single source:
// lang/ at the project root, copied in at build time). Format:
//   key=value          one entry per line
//   # comment          lines starting with # are ignored
//   {0} {1} ...        positional placeholders
//   \n \r \t \\        escape sequences in values
// Missing keys fall back to en-US, then to the key itself. Adding a new
// language only requires dropping a new <code>.lang file into lang/.
"use strict";

var GCF_I18N = (function () {
  var FALLBACK = "en-US";
  var dict = {};
  var fallbackDict = {};
  var currentCode = FALLBACK;
  var cache = {}; // code -> Promise<dict>

  function unescapeValue(v) {
    return v.replace(/\\(.)/g, function (m, c) {
      switch (c) {
        case "n": return "\n";
        case "r": return "\r";
        case "t": return "\t";
        case "\\": return "\\";
        default: return m; // unknown escapes are kept as-is
      }
    });
  }

  function parseLang(text) {
    var out = {};
    String(text).split(/\r\n|\r|\n/).forEach(function (line) {
      var trimmed = line.trim();
      if (!trimmed || trimmed.charAt(0) === "#") return;
      var eq = line.indexOf("=");
      if (eq < 0) return;
      var key = line.slice(0, eq).trim();
      if (!key) return;
      out[key] = unescapeValue(line.slice(eq + 1).trim());
    });
    return out;
  }

  function format(template, args) {
    return String(template).replace(/\{(\d+)\}/g, function (m, i) {
      var v = args[Number(i)];
      return v == null ? m : String(v);
    });
  }

  // setting: "auto" | "ja-JP" | "en-US" | any other <code> with a .lang file.
  function resolveCode(setting, browserLang) {
    if (setting && setting !== "auto") return setting;
    var lang = browserLang || (typeof navigator !== "undefined" ? navigator.language : "") || "";
    return /^ja\b|^ja-/i.test(lang) ? "ja-JP" : FALLBACK;
  }

  function loadDict(code) {
    if (!cache[code]) {
      var url = chrome.runtime.getURL("lang/" + code + ".lang");
      cache[code] = fetch(url)
        .then(function (r) {
          if (!r.ok) throw new Error("lang file not found: " + code);
          return r.text();
        })
        .then(parseLang)
        .catch(function () {
          return {};
        });
    }
    return cache[code];
  }

  // Loads the language for the given setting; resolves to the actual code.
  function init(setting) {
    var code = resolveCode(setting);
    return Promise.all([loadDict(code), loadDict(FALLBACK)]).then(function (dicts) {
      dict = dicts[0];
      fallbackDict = dicts[1];
      currentCode = code;
      return code;
    });
  }

  function t(key) {
    var args = Array.prototype.slice.call(arguments, 1);
    var template = dict[key];
    if (template == null) template = fallbackDict[key];
    if (template == null) template = key;
    return format(template, args);
  }

  // Applies translations to elements carrying data-i18n attributes.
  function applyToDocument(root) {
    var scope = root || document;
    scope.querySelectorAll("[data-i18n]").forEach(function (el) {
      el.textContent = t(el.getAttribute("data-i18n"));
    });
    scope.querySelectorAll("[data-i18n-placeholder]").forEach(function (el) {
      el.placeholder = t(el.getAttribute("data-i18n-placeholder"));
    });
    scope.querySelectorAll("[data-i18n-title]").forEach(function (el) {
      el.title = t(el.getAttribute("data-i18n-title"));
    });
    if (typeof document !== "undefined" && scope === document) {
      document.documentElement.lang = currentCode;
    }
  }

  return {
    parseLang: parseLang,
    format: format,
    resolveCode: resolveCode,
    init: init,
    t: t,
    applyToDocument: applyToDocument,
    get code() {
      return currentCode;
    },
  };
})();

// Allow Node-based tests to import the parser without a browser.
if (typeof module !== "undefined" && module.exports) {
  module.exports = GCF_I18N;
}
