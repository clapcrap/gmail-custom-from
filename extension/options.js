// Options page: sender profile CRUD. Passwords go to the native helper
// (Windows Credential Manager); they are never written to chrome.storage.
"use strict";

const $ = (id) => document.getElementById(id);
const t = (key, ...args) => GCF_I18N.t(key, ...args);

let profiles = [];
let defaultProfileId = "";
let editingId = null; // null = new profile
let languageSetting = "auto";

function native(request) {
  return new Promise((resolve) => {
    chrome.runtime.sendMessage({ type: "native", request: request }, (response) => {
      if (chrome.runtime.lastError) {
        resolve({ ok: false, error: chrome.runtime.lastError.message });
      } else {
        resolve(response || { ok: false, error: t("common.noResponse") });
      }
    });
  });
}

function showResult(ok, text) {
  const box = $("result");
  box.hidden = false;
  box.className = "result " + (ok ? "ok" : "ng");
  box.textContent = text;
}

function newId() {
  if (crypto.randomUUID) return crypto.randomUUID();
  return "p-" + Date.now().toString(36) + "-" + Math.random().toString(36).slice(2, 10);
}

function loadAll() {
  return new Promise((resolve) => {
    chrome.storage.local.get(["profiles", "defaultProfileId", "closeDraftAfterSend", "language"], (items) => {
      profiles = Array.isArray(items.profiles) ? items.profiles : [];
      defaultProfileId = items.defaultProfileId || "";
      $("close-draft-default").checked = items.closeDraftAfterSend !== false;
      languageSetting = items.language || "auto";
      $("language-select").value = languageSetting;
      resolve();
    });
  });
}

function saveStorage() {
  return new Promise((resolve) => {
    chrome.storage.local.set(
      { profiles: profiles, defaultProfileId: defaultProfileId },
      resolve
    );
  });
}

function renderList() {
  const list = $("profile-list");
  list.innerHTML = "";
  if (profiles.length === 0) {
    const li = document.createElement("li");
    li.className = "empty";
    li.textContent = t("options.emptyProfileList");
    list.appendChild(li);
    return;
  }
  for (const p of profiles) {
    const li = document.createElement("li");
    if (p.id === editingId) li.className = "selected";
    const addr = document.createElement("div");
    addr.className = "addr";
    addr.textContent = p.fromAddress;
    if (p.id === defaultProfileId) {
      const badge = document.createElement("span");
      badge.className = "badge";
      badge.textContent = t("options.defaultBadge");
      addr.appendChild(badge);
    }
    const meta = document.createElement("div");
    meta.className = "meta";
    meta.textContent =
      (p.displayName ? p.displayName + " / " : "") +
      p.smtpHost + ":" + p.port +
      (p.security === "ssl" ? " (SSL/TLS)" : " (STARTTLS)");
    li.appendChild(addr);
    li.appendChild(meta);
    li.addEventListener("click", () => editProfile(p.id));
    list.appendChild(li);
  }
}

async function refreshPasswordHint() {
  const hint = $("password-hint");
  if (!editingId) {
    hint.textContent = t("options.passwordHintNew");
    return;
  }
  const resp = await native({ action: "hasPassword", profileId: editingId });
  if (resp.ok && resp.data && resp.data.hasPassword) {
    hint.textContent = t("options.passwordHintSaved");
  } else if (resp.ok) {
    hint.textContent = t("options.passwordHintNotSaved");
  } else {
    hint.textContent = t("options.passwordHintUnknown");
  }
}

function editProfile(id) {
  const p = profiles.find((x) => x.id === id);
  if (!p) return;
  editingId = id;
  $("editor-title").textContent = t("options.editorTitle");
  $("f-display-name").value = p.displayName || "";
  $("f-from-address").value = p.fromAddress || "";
  $("f-smtp-host").value = p.smtpHost || "";
  $("f-security").value = p.security || "ssl";
  $("f-port").value = p.port || 465;
  $("f-username").value = p.username || "";
  $("f-password").value = "";
  $("f-default").checked = p.id === defaultProfileId;
  $("btn-delete").disabled = false;
  renderList();
  refreshPasswordHint();
}

function newProfile() {
  editingId = null;
  $("editor-title").textContent = t("options.newProfileTitle");
  $("profile-form").reset();
  $("f-security").value = "ssl";
  $("f-port").value = 465;
  $("f-default").checked = profiles.length === 0;
  $("btn-delete").disabled = true;
  renderList();
  refreshPasswordHint();
}

function formProfile() {
  return {
    id: editingId || newId(),
    displayName: $("f-display-name").value.trim(),
    fromAddress: $("f-from-address").value.trim(),
    smtpHost: $("f-smtp-host").value.trim(),
    security: $("f-security").value,
    port: parseInt($("f-port").value, 10),
    username: $("f-username").value.trim(),
  };
}

function validate(p) {
  if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(p.fromAddress)) return t("options.validateFrom");
  if (!p.smtpHost) return t("options.validateSmtpHost");
  if (!p.port || p.port < 1 || p.port > 65535) return t("options.validatePort");
  if (!p.username) return t("options.validateUsername");
  return "";
}

async function onSave(ev) {
  ev.preventDefault();
  const p = formProfile();
  const err = validate(p);
  if (err) {
    showResult(false, err);
    return;
  }
  const password = $("f-password").value;
  if (!editingId && !password) {
    showResult(false, t("options.passwordRequiredNew"));
    return;
  }
  if (password) {
    const resp = await native({
      action: "setPassword",
      profileId: p.id,
      profile: p,
      password: password,
    });
    if (!resp.ok) {
      showResult(false, t("options.passwordSaveFailed", resp.error));
      return;
    }
  }
  const idx = profiles.findIndex((x) => x.id === p.id);
  if (idx >= 0) profiles[idx] = p;
  else profiles.push(p);
  if ($("f-default").checked || !defaultProfileId) {
    defaultProfileId = p.id;
  }
  await saveStorage();
  editingId = p.id;
  $("f-password").value = "";
  renderList();
  refreshPasswordHint();
  showResult(true, t("options.saved", p.fromAddress));
}

async function onDelete() {
  if (!editingId) return;
  const p = profiles.find((x) => x.id === editingId);
  if (!confirm(t("options.deleteConfirm", p ? p.fromAddress : editingId))) {
    return;
  }
  await native({ action: "deletePassword", profileId: editingId });
  profiles = profiles.filter((x) => x.id !== editingId);
  if (defaultProfileId === editingId) {
    defaultProfileId = profiles.length ? profiles[0].id : "";
  }
  await saveStorage();
  showResult(true, t("options.deleted"));
  if (profiles.length) editProfile(profiles[0].id);
  else newProfile();
}

async function withBusy(btn, fn) {
  btn.disabled = true;
  try {
    await fn();
  } finally {
    btn.disabled = false;
  }
}

async function onTestConnection() {
  const p = formProfile();
  const err = validate(p);
  if (err) {
    showResult(false, err);
    return;
  }
  await withBusy($("btn-test-connection"), async () => {
    showResult(true, t("options.testingConnection"));
    const resp = await native({
      action: "testConnection",
      profile: p,
      password: $("f-password").value,
    });
    if (resp.ok) {
      showResult(true, (resp.data && resp.data.detail) || t("options.testConnectionSuccess"));
    } else {
      showResult(false, t("options.testConnectionFailed", resp.error));
    }
  });
}

async function onTestSend() {
  const p = formProfile();
  const err = validate(p);
  if (err) {
    showResult(false, err);
    return;
  }
  const to = $("test-to").value.trim();
  if (!to) {
    showResult(false, t("options.testToRequired"));
    return;
  }
  await withBusy($("btn-test-send"), async () => {
    showResult(true, t("options.testingSend"));
    const resp = await native({
      action: "sendTest",
      profile: p,
      password: $("f-password").value,
      testTo: to,
    });
    if (resp.ok) {
      showResult(true, t("options.testSent", to, p.fromAddress));
    } else {
      showResult(false, t("options.testSendFailed", resp.error));
    }
  });
}

async function checkHelper() {
  const status = $("helper-status");
  const resp = await native({ action: "ping" });
  if (resp.ok) {
    status.textContent = t("common.helperConnected", resp.data && resp.data.version);
    status.className = "status ok";
  } else {
    status.textContent = resp.error ? t("common.helperNotConnectedDetail", resp.error) : t("common.helperNotConnected");
    status.className = "status ng";
  }
}

document.addEventListener("DOMContentLoaded", async () => {
  $("btn-new").addEventListener("click", newProfile);
  $("profile-form").addEventListener("submit", onSave);
  $("btn-delete").addEventListener("click", onDelete);
  $("btn-test-connection").addEventListener("click", onTestConnection);
  $("btn-test-send").addEventListener("click", onTestSend);
  $("f-security").addEventListener("change", () => {
    const port = $("f-port");
    if ($("f-security").value === "ssl" && port.value === "587") port.value = 465;
    if ($("f-security").value === "starttls" && port.value === "465") port.value = 587;
  });
  $("close-draft-default").addEventListener("change", (ev) => {
    chrome.storage.local.set({ closeDraftAfterSend: ev.target.checked });
  });
  $("language-select").addEventListener("change", async (ev) => {
    const setting = ev.target.value;
    chrome.storage.local.set({ language: setting });
    await GCF_I18N.init(setting);
    GCF_I18N.applyToDocument(document);
    renderList();
    $("editor-title").textContent = t(editingId ? "options.editorTitle" : "options.newProfileTitle");
    refreshPasswordHint();
    checkHelper();
  });

  await loadAll();
  await GCF_I18N.init(languageSetting);
  GCF_I18N.applyToDocument(document);
  renderList();
  if (profiles.length) editProfile(defaultProfileId || profiles[0].id);
  else newProfile();
  checkHelper();
});
