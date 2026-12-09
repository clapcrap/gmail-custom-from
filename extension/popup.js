"use strict";

const t = (key, ...args) => GCF_I18N.t(key, ...args);

document.getElementById("btn-options").addEventListener("click", () => {
  chrome.runtime.openOptionsPage();
});

chrome.storage.local.get(["profiles", "language"], async (items) => {
  await GCF_I18N.init(items.language || "auto");
  GCF_I18N.applyToDocument(document);
  const n = Array.isArray(items.profiles) ? items.profiles.length : 0;
  document.getElementById("profile-info").textContent =
    n > 0 ? t("popup.profilesRegistered", n) : t("popup.noProfiles");

  chrome.runtime.sendMessage({ type: "native", request: { action: "ping" } }, (response) => {
    const status = document.getElementById("helper-status");
    if (!chrome.runtime.lastError && response && response.ok) {
      status.textContent = t("common.helperConnected", response.data && response.data.version);
      status.className = "status ok";
    } else {
      const detail = (response && response.error) || (chrome.runtime.lastError && chrome.runtime.lastError.message) || "";
      status.textContent = detail ? t("common.helperNotConnectedDetail", detail) : t("common.helperNotConnected");
      status.className = "status ng";
    }
  });
});
