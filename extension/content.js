// Content script: adds a "send via custom domain" button + sender profile
// selector to Gmail compose windows, extracts the draft, and asks the
// background worker to send it through the native helper (SMTP).
// All display strings come from the .lang files via GCF_I18N (i18n.js is
// loaded before this script). Japanese literals below are Gmail DOM
// detection constants only (matching Gmail's own UI labels), not display
// strings.
"use strict";

(function () {
  const STORAGE_KEYS = ["profiles", "defaultProfileId", "closeDraftAfterSend", "language"];
  const t = (key, ...args) => GCF_I18N.t(key, ...args);
  let profiles = [];
  let defaultProfileId = "";
  let closeDraftDefault = true;
  let lastSelectedProfileId = "";

  function loadSettings() {
    return new Promise((resolve) => {
      chrome.storage.local.get(STORAGE_KEYS, (items) => {
        profiles = Array.isArray(items.profiles) ? items.profiles : [];
        defaultProfileId = items.defaultProfileId || "";
        closeDraftDefault = items.closeDraftAfterSend !== false;
        // (Re)load the .lang file so language changes in the options page
        // are reflected in already-open Gmail tabs.
        GCF_I18N.init(items.language || "auto").then(() => resolve());
      });
    });
  }

  chrome.storage.onChanged.addListener((changes, area) => {
    if (area !== "local") return;
    loadSettings().then(refreshAllBars);
  });

  function profileLabel(p) {
    return p.displayName ? p.displayName + " <" + p.fromAddress + ">" : p.fromAddress;
  }

  function fillProfileSelect(select, selectedId) {
    select.innerHTML = "";
    if (profiles.length === 0) {
      const opt = document.createElement("option");
      opt.value = "";
      opt.textContent = t("content.noProfileOption");
      select.appendChild(opt);
      return;
    }
    for (const p of profiles) {
      const opt = document.createElement("option");
      opt.value = p.id;
      opt.textContent = profileLabel(p);
      select.appendChild(opt);
    }
    const wanted = selectedId || defaultProfileId;
    if (wanted && profiles.some((p) => p.id === wanted)) {
      select.value = wanted;
    }
  }

  function refreshAllBars() {
    document.querySelectorAll(".gcf-bar").forEach((bar) => {
      const sel = bar.querySelector(".gcf-profile-select");
      if (sel) {
        sel.title = t("content.profileSelectTitle");
        fillProfileSelect(sel, sel.value);
      }
      const btn = bar.querySelector(".gcf-send-btn");
      if (btn) btn.textContent = t("content.sendButton");
    });
  }

  // ---- Gmail compose detection ----

  function findComposeDialogs() {
    const dialogs = [];
    document.querySelectorAll('div[role="dialog"]').forEach((d) => {
      if (d.querySelector('input[name="subjectbox"]')) dialogs.push(d);
    });
    return dialogs;
  }

  // Detection constants: these match Gmail's own Send button label in
  // Japanese / English Gmail. They are not display strings of this
  // extension, so they intentionally stay hardcoded.
  const GMAIL_SEND_LABELS = ["送信", "Send"];

  function findSendButton(dialog) {
    const candidates = dialog.querySelectorAll('div[role="button"], button');
    for (const el of candidates) {
      const text = (el.textContent || "").trim();
      const label = el.getAttribute("aria-label") || "";
      if (GMAIL_SEND_LABELS.some((l) => text === l || label.startsWith(l))) {
        return el;
      }
    }
    return null;
  }

  // The compose footer row: climb from the Send button until an ancestor
  // spans most of the dialog width. The bar goes in as its own row above
  // the footer, because Gmail re-renders the footer row itself and wipes
  // foreign elements placed inside it.
  function findFooterRow(dialog, sendBtn) {
    let node = sendBtn;
    while (node.parentElement && node.parentElement !== dialog) {
      node = node.parentElement;
      if (dialog.clientWidth > 0 && node.offsetWidth >= dialog.clientWidth * 0.75) break;
    }
    return node;
  }

  function injectBar(dialog) {
    if (dialog.querySelector(".gcf-bar")) return;
    const sendBtn = findSendButton(dialog);
    if (!sendBtn || !sendBtn.parentElement) return;

    const bar = document.createElement("div");
    bar.className = "gcf-bar";

    const select = document.createElement("select");
    select.className = "gcf-profile-select";
    select.title = t("content.profileSelectTitle");
    fillProfileSelect(select, lastSelectedProfileId);
    select.addEventListener("change", () => {
      lastSelectedProfileId = select.value;
    });

    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "gcf-send-btn";
    btn.textContent = t("content.sendButton");
    btn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      onSendClick(dialog, select);
    });

    bar.appendChild(select);
    bar.appendChild(btn);

    const footerRow = findFooterRow(dialog, sendBtn);
    const parent = footerRow.parentElement;
    if (!parent) return;
    if (footerRow.tagName === "TR") {
      // Gmail compose is table-based; a bare div inside a table gets
      // foster-parented out by the browser, so wrap in a proper row.
      const tr = document.createElement("tr");
      tr.className = "gcf-bar-row";
      const td = document.createElement("td");
      td.colSpan = 10;
      td.appendChild(bar);
      tr.appendChild(td);
      parent.insertBefore(tr, footerRow);
    } else {
      parent.insertBefore(bar, footerRow);
    }
  }

  let scanTimer = null;
  function scheduleScan() {
    if (scanTimer) return;
    scanTimer = setTimeout(() => {
      scanTimer = null;
      findComposeDialogs().forEach(injectBar);
    }, 300);
  }

  // ---- Draft extraction ----

  function chipField(chip, dialog) {
    // Recipient chips live in the same table cell as their input element.
    let node = chip;
    while (node && node !== dialog) {
      if (node.tagName === "TD" || node.tagName === "TR") {
        const input = node.querySelector('input[name="to"], input[name="cc"], input[name="bcc"]');
        if (input) return input.getAttribute("name");
      }
      node = node.parentElement;
    }
    return "to";
  }

  function extractRecipients(dialog) {
    const result = { to: [], cc: [], bcc: [] };
    const seen = { to: new Set(), cc: new Set(), bcc: new Set() };

    const add = (field, value) => {
      const v = (value || "").trim();
      if (!v) return;
      const key = v.toLowerCase();
      if (seen[field].has(key)) return;
      seen[field].add(key);
      result[field].push(v);
    };

    dialog.querySelectorAll("[email]").forEach((chip) => {
      const email = chip.getAttribute("email");
      if (!email) return;
      const name = chip.getAttribute("name") || "";
      const field = chipField(chip, dialog);
      add(field, name && name !== email ? name + " <" + email + ">" : email);
    });

    // Text typed but not yet turned into a chip.
    for (const field of ["to", "cc", "bcc"]) {
      const input = dialog.querySelector('input[name="' + field + '"]');
      if (input && input.value) {
        input.value.split(/[,;\n]/).forEach((part) => add(field, part));
      }
    }
    return result;
  }

  function extractDraft(dialog) {
    const subjectInput = dialog.querySelector('input[name="subjectbox"]');
    const bodyEl =
      dialog.querySelector('div[g_editable="true"]') ||
      dialog.querySelector('div[role="textbox"][contenteditable="true"]');
    const recipients = extractRecipients(dialog);
    // Detection constants: Gmail's own "remove attachment" aria-labels
    // (Japanese / English), not display strings of this extension.
    const hasAttachment = !!dialog.querySelector(
      '[download_url], [aria-label*="添付ファイルを削除"], [aria-label*="Remove attachment"]'
    );
    return {
      to: recipients.to,
      cc: recipients.cc,
      bcc: recipients.bcc,
      subject: subjectInput ? subjectInput.value : "",
      html: bodyEl ? bodyEl.innerHTML : "",
      text: bodyEl ? bodyEl.innerText : "",
      hasAttachment: hasAttachment,
    };
  }

  // ---- Confirmation dialog ----

  function el(tag, className, text) {
    const e = document.createElement(tag);
    if (className) e.className = className;
    if (text != null) e.textContent = text;
    return e;
  }

  function fieldRow(labelText, input) {
    const wrap = el("div", "gcf-field");
    wrap.appendChild(el("label", null, labelText));
    wrap.appendChild(input);
    return wrap;
  }

  function textInput(value) {
    const i = document.createElement("input");
    i.type = "text";
    i.value = value;
    return i;
  }

  function splitAddresses(value) {
    return value
      .split(/[,;\n]/)
      .map((s) => s.trim())
      .filter(Boolean);
  }

  function showToast(message, ms) {
    const toast = el("div", "gcf-toast", message);
    document.body.appendChild(toast);
    setTimeout(() => toast.remove(), ms || 4500);
  }

  function onSendClick(dialog, barSelect) {
    if (profiles.length === 0) {
      showToast(t("content.noProfileToast"));
      chrome.runtime.sendMessage({ type: "openOptions" });
      return;
    }
    const draft = extractDraft(dialog);
    showConfirm(dialog, draft, barSelect.value);
  }

  function showConfirm(dialog, draft, selectedProfileId) {
    const overlay = el("div", "gcf-overlay");
    const modal = el("div", "gcf-modal");
    modal.appendChild(el("h2", null, t("content.confirmTitle")));

    const profileSelect = document.createElement("select");
    fillProfileSelect(profileSelect, selectedProfileId);
    modal.appendChild(fieldRow(t("content.from"), profileSelect));

    const toInput = textInput(draft.to.join(", "));
    const ccInput = textInput(draft.cc.join(", "));
    const bccInput = textInput(draft.bcc.join(", "));
    const subjectInput = textInput(draft.subject);
    modal.appendChild(fieldRow(t("content.to"), toInput));
    modal.appendChild(fieldRow(t("content.cc"), ccInput));
    modal.appendChild(fieldRow(t("content.bcc"), bccInput));
    modal.appendChild(fieldRow(t("content.subject"), subjectInput));

    const previewWrap = el("div", "gcf-field");
    previewWrap.appendChild(el("label", null, t("content.bodyPreview")));
    previewWrap.appendChild(el("div", "gcf-body-preview", draft.text || t("content.emptyBody")));
    modal.appendChild(previewWrap);

    if (draft.hasAttachment) {
      modal.appendChild(
        el("div", "gcf-warn", t("content.attachmentWarning"))
      );
    }

    const radioRow = el("div", "gcf-radio-row");
    const closeLabel = el("label");
    const closeRadio = document.createElement("input");
    closeRadio.type = "radio";
    closeRadio.name = "gcf-after";
    closeRadio.checked = closeDraftDefault;
    closeLabel.appendChild(closeRadio);
    closeLabel.appendChild(document.createTextNode(" " + t("content.discardDraft")));
    const keepLabel = el("label");
    const keepRadio = document.createElement("input");
    keepRadio.type = "radio";
    keepRadio.name = "gcf-after";
    keepRadio.checked = !closeDraftDefault;
    keepLabel.appendChild(keepRadio);
    keepLabel.appendChild(document.createTextNode(" " + t("content.keepDraft")));
    radioRow.appendChild(closeLabel);
    radioRow.appendChild(keepLabel);
    modal.appendChild(radioRow);

    const errorBox = el("div", "gcf-error");
    errorBox.style.display = "none";
    modal.appendChild(errorBox);

    const actions = el("div", "gcf-actions");
    const cancelBtn = el("button", "gcf-btn-cancel", t("content.cancel"));
    const sendBtn = el("button", "gcf-btn-send", t("content.send"));
    actions.appendChild(cancelBtn);
    actions.appendChild(sendBtn);
    modal.appendChild(actions);

    overlay.appendChild(modal);
    document.body.appendChild(overlay);

    const close = () => overlay.remove();
    cancelBtn.addEventListener("click", close);
    overlay.addEventListener("click", (ev) => {
      if (ev.target === overlay) close();
    });

    sendBtn.addEventListener("click", () => {
      const profile = profiles.find((p) => p.id === profileSelect.value);
      if (!profile) {
        errorBox.textContent = t("content.selectProfile");
        errorBox.style.display = "block";
        return;
      }
      const message = {
        to: splitAddresses(toInput.value),
        cc: splitAddresses(ccInput.value),
        bcc: splitAddresses(bccInput.value),
        subject: subjectInput.value,
        html: draft.html,
        text: draft.text,
      };
      if (message.to.length + message.cc.length + message.bcc.length === 0) {
        errorBox.textContent = t("content.enterRecipient");
        errorBox.style.display = "block";
        return;
      }
      sendBtn.disabled = true;
      sendBtn.textContent = t("content.sending");
      errorBox.style.display = "none";

      chrome.runtime.sendMessage(
        { type: "native", request: { action: "send", profile: profile, message: message } },
        (response) => {
          if (chrome.runtime.lastError) {
            sendBtn.disabled = false;
            sendBtn.textContent = t("content.send");
            errorBox.textContent = chrome.runtime.lastError.message;
            errorBox.style.display = "block";
            return;
          }
          if (response && response.ok) {
            close();
            showToast(t("content.sentToast", profile.fromAddress));
            if (closeRadio.checked) {
              discardDraft(dialog);
            }
          } else {
            sendBtn.disabled = false;
            sendBtn.textContent = t("content.send");
            errorBox.textContent = (response && response.error) || t("content.sendFailed");
            errorBox.style.display = "block";
          }
        }
      );
    });
  }

  // Best-effort: discard the Gmail draft after a successful send.
  // The Japanese literals below are detection constants matching Gmail's
  // own "discard draft" / confirmation button labels (Japanese and
  // English Gmail), not display strings of this extension.
  function discardDraft(dialog) {
    const discardBtn =
      dialog.querySelector('[aria-label*="下書きを破棄"]') ||
      dialog.querySelector('[data-tooltip*="下書きを破棄"]') ||
      dialog.querySelector('[aria-label*="Discard draft"]') ||
      dialog.querySelector('[data-tooltip*="Discard draft"]');
    if (!discardBtn) {
      showToast(t("content.discardFailedToast"), 6000);
      return;
    }
    discardBtn.click();
    // Gmail may show a confirmation dialog; click its discard/OK button.
    let tries = 0;
    const timer = setInterval(() => {
      tries++;
      const buttons = document.querySelectorAll('div[role="alertdialog"] button, div[role="dialog"] button');
      for (const b of buttons) {
        const t = (b.textContent || "").trim();
        if (t === "破棄" || t === "OK" || t === "Discard") {
          b.click();
          break;
        }
      }
      if (!document.body.contains(dialog) || tries > 10) {
        clearInterval(timer);
      }
    }, 300);
  }

  // ---- Boot ----

  loadSettings().then(scheduleScan);
  const observer = new MutationObserver(scheduleScan);
  observer.observe(document.body, { childList: true, subtree: true });
  setInterval(() => {
    findComposeDialogs().forEach(injectBar);
  }, 1000);
})();
