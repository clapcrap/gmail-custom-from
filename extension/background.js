// Background service worker: relays Native Messaging requests from the
// content script / options page to the Windows helper program.
"use strict";

importScripts("i18n.js");

const HOST_NAME = "com.gmailcustomfrom.smtp_helper";
let seq = 0;

// Resolves the display language from storage and loads its .lang file.
// The resolved code is also passed to the helper so its error messages
// come back in the same language.
function loadLanguage() {
  return new Promise((resolve) => {
    chrome.storage.local.get(["language"], (items) => {
      GCF_I18N.init(items.language || "auto").then(resolve);
    });
  });
}

async function sendNative(request) {
  const code = await loadLanguage();
  const req = Object.assign({}, request, { id: String(++seq), lang: code });
  return new Promise((resolve) => {
    try {
      chrome.runtime.sendNativeMessage(HOST_NAME, req, (response) => {
        const err = chrome.runtime.lastError;
        if (err) {
          resolve({
            ok: false,
            error: GCF_I18N.t("background.helperConnectFailed", err.message),
          });
          return;
        }
        if (!response) {
          resolve({ ok: false, error: GCF_I18N.t("background.noResponse") });
          return;
        }
        resolve(response);
      });
    } catch (e) {
      resolve({ ok: false, error: GCF_I18N.t("background.callError", e.message) });
    }
  });
}

chrome.runtime.onMessage.addListener((msg, sender, sendResponse) => {
  if (!msg || typeof msg.type !== "string") return false;
  if (msg.type === "native") {
    sendNative(msg.request || {}).then(sendResponse);
    return true; // async response
  }
  if (msg.type === "openOptions") {
    chrome.runtime.openOptionsPage();
    sendResponse({ ok: true });
    return false;
  }
  return false;
});
