# Custom Domain Sender for Gmail v0.2.0

A personal Chrome extension that sends mail from the Gmail compose window using **your own domain address as the From address**, via your rental server's SMTP.

Gmail's built-in "Add another email address (Send as)" remains supported for third-party addresses and custom domains, including external SMTP servers (Google Help, updated Dec 16, 2026). This extension is not a replacement for Send as: it sends directly through your rental server's SMTP without using Gmail's sending at all, supports multiple sender profiles, and stores passwords in Windows Credential Manager. If Send as covers your needs, it is fine to keep using it.

The UI is available in Japanese and English (via .lang files, see below).

## Components

- **Chrome extension** (`extension/`): adds a sender selector and a "Send via custom domain" button to the Gmail compose window
- **Helper program** (`helper/gmail-custom-from-helper.exe`): handles SMTP sending and password storage on your PC, because a Chrome extension cannot open SMTP connections itself (Native Messaging)
- **Language files** (`lang/`): all UI strings are loaded from `ja-JP.lang` / `en-US.lang`
- No relay server is needed, and there are no monthly fees

## Installation

Order matters: **load the extension first, then register the helper**.

### 1. Extract the ZIP

Extract the ZIP to any folder (e.g. `C:\Tools\gmail-custom-from`). Do not move or delete that folder afterwards, because the extension keeps referencing it.

### 2. Load the extension

1. Open `chrome://extensions` in Chrome
2. Turn on "Developer mode" (top right)
3. Click "Load unpacked" and select the **`extension` folder** inside the extracted folder
4. "Custom Domain Sender for Gmail" should appear (the extension ID is fixed to `lchimdjhkmhojhgimhccmijfehokjjjn`)

### 3. Register the helper program

1. Double-click **`install.bat`** in the extracted folder
   - The helper and the language files are placed in `%LOCALAPPDATA%\GmailCustomFrom\` and registered with Chrome (HKCU registry, no admin rights needed)
   - Messages follow your Windows display language (Japanese / English)
2. **Restart Chrome**
3. Click the extension icon and confirm it says "Helper: connected"

### 4. Set up a sender profile

1. Extension icon → "Open settings"
2. Create a profile with "+ New"
   - **Display name**: the name shown to recipients (e.g. Taro Yamada)
   - **From address**: your custom-domain address (e.g. `info@example.com`)
   - **SMTP server**: the outgoing server name from your rental server (e.g. `smtp.example.com`)
   - **Encryption / Port**: usually "SSL/TLS (465)" or "STARTTLS (587)"; follow your rental server's instructions
   - **SMTP username**: usually the full email address
   - **Password**: the mailbox password
3. "Save", then "Test connection" to verify connection, authentication, and From-address acceptance (no mail is sent)
4. Optionally use "Send test mail" to actually send one message to another address of yours

Register multiple profiles if you use several From addresses. Most rental servers reject a From address that does not match the authenticated mailbox, so each sender needs its own mailbox (or an allowed alias) and credentials.

### Updating from an older version

1. Extract the new ZIP and overwrite the existing extension folder (keeping the same folder preserves your profiles; passwords stay in Windows Credential Manager)
2. Reload the extension at `chrome://extensions`
3. Run the new `install.bat` (replaces the helper and language files)
4. Reload your Gmail tab

## Usage

1. Compose a message in Gmail as usual (recipients, subject, body)
2. In the dark bar at the bottom of the compose window, **select a sender profile**
3. Press **"Send via custom domain"**
4. Check the From, To/Cc/Bcc, and subject in the confirmation dialog (recipients and subject can be edited there)
5. Choose "Discard the draft after sending" or "Keep the draft", then press "Send"

Mail is sent through your rental server's SMTP and does not appear in Gmail's Sent folder (see Limitations).

## Display language and .lang files

- On the settings page, "Display language" offers **Auto (browser language) / 日本語 / English**. The default is Auto: Japanese if the browser language is Japanese, English otherwise
- Changing the language applies to the popup, the settings page, the bar and confirmation dialog in already-open Gmail tabs, and the helper's error messages
- No UI string is hardcoded; everything is loaded from .lang files

### .lang file format

- File name is `<language-code>.lang` (e.g. `ja-JP.lang`, `en-US.lang`), saved as UTF-8
- One entry per line in `key=value` form. Lines starting with `#` are comments; blank lines are ignored
- `{0}`, `{1}`, ... in a value are replaced with actual values (addresses, counts, etc.) when displayed
- Escapes: `\n` (newline), `\r`, `\t` (tab), `\\` (backslash). Any other `\x` is kept as-is
- A missing key falls back to English (en-US), and then to the key name itself
- If a key appears more than once, the last line wins

### Adding a new language

1. Copy `en-US.lang` to `<language-code>.lang` (e.g. `fr-FR.lang`) and translate only the values (keep the keys unchanged)
2. Extension side: place it in `extension/lang/`
3. Helper side: place it in `%LOCALAPPDATA%\GmailCustomFrom\lang\` (install.bat copies the package's `lang/` folder there)
4. The settings page only offers Auto / Japanese / English, but with "Auto" the file is loaded when the browser language matches. To select it explicitly, set the extension storage key `language` to the language code

Note: the extension name and description in the manifest cannot read .lang files due to Chrome's design, so those two strings use Chrome's standard `_locales/ja` and `_locales/en` instead.

## Notes

- The helper program (exe) is not code-signed, so Windows SmartScreen may show a warning when you run it after downloading
- The extension is distributed outside the Chrome Web Store. It must be loaded in Developer mode, and Chrome may show a notice about installing from outside the store
- The manifest contains a public key, so the extension ID is the same for everyone who installs it (this does not affect each user's own environment)

## Security

- **Passwords are stored in Windows Credential Manager** (target name `GmailCustomFrom/<profileId>`), never in extension storage
- Only the helper handles passwords. They pass from the extension to the helper over local Native Messaging only when saving, or when testing with an unsaved password
- SMTP always uses TLS (465: implicit TLS / 587: STARTTLS) with certificate verification. Unencrypted connections are not possible
- The helper only accepts connections from this extension (fixed ID)
- Deleting a profile also deletes its saved password. `uninstall.bat` deletes all saved passwords

## Limitations

- **Attachments are not sent** (the confirmation dialog warns if the draft has attachments)
- **No sent copy is saved** (neither in Gmail's Sent folder nor on the rental server; Bcc yourself if you need a copy)
- **Reply threading is not preserved** (no In-Reply-To headers, so replies may not thread on the recipient's side; the "Re:" subject is sent as-is)
- You can only send from addresses your rental server allows (usually the authenticated mailbox itself or an approved alias). You cannot freely use uncreated addresses
- Windows only (the helper is a Windows exe)
- Gmail UI changes may break the button injection or recipient extraction; in that case, type or fix the recipients in the confirmation dialog

## Troubleshooting

### "Cannot connect to the helper"

- Make sure `install.bat` has been run, then restart Chrome
- Check at `chrome://extensions` that the extension ID is `lchimdjhkmhojhgimhccmijfehokjjjn` (reloading from a different folder can change the ID)
- Check that `%LOCALAPPDATA%\GmailCustomFrom\gmail-custom-from-helper.exe` exists and has not been quarantined by antivirus software

### "SMTP authentication failed (535)" in the connection test

- Check the username (usually the full email address) and password
- Check that SMTP authentication is enabled on the rental server side

### "The From address was rejected by the server (553 etc.)"

- Most rental servers reject a From address different from the authenticated mailbox. Match the profile's username/password to the From address's mailbox
- If you want to send from an alias, check that the rental server allows sending from that alias

### Cannot connect / timeouts

- Check the SMTP server name, port, and encryption combination (465 = SSL/TLS, 587 = STARTTLS is typical)
- Check that your provider or security software is not blocking outbound ports 465/587

### The send button does not appear in the Gmail compose window

- Reload the Gmail tab
- Check that the extension is enabled at `chrome://extensions`

### Recipients are not extracted correctly

- Extraction depends on Gmail's page structure and can fail; type or fix the recipients in the confirmation dialog before sending

### The display language does not switch

- Re-select the language on the settings page and reload the Gmail tab
- If only the helper's errors are in the wrong language, re-run `install.bat` to reinstall the language files

## Uninstalling

1. Double-click `uninstall.bat` (unregisters the helper and deletes saved passwords; use `uninstall.bat -KeepCredentials` to keep them)
2. Remove the extension at `chrome://extensions`
3. Delete the extracted folder

## Development notes

- If you use the source directly, first run `python3 make_icons.py` to generate the icons (icon PNGs are not included in the repository; it uses only the standard library)
- Sources: the extension is in `extension/`, the helper is Go (standard library only) in `helper/`, and the master language files are in `lang/`
- Build: `./build.sh` (syncs .lang files, checks key parity, runs unit tests, cross-compiles, and creates the ZIP)
- Rebuilding the helper manually: in `helper/`, run `GOOS=windows GOARCH=amd64 go build -o gmail-custom-from-helper.exe .` (ja-JP/en-US .lang files are embedded in the exe; a `lang/` folder next to the exe takes precedence)
- The extension ID is fixed by the `key` in `manifest.json`. Changing the key changes the ID and requires re-registering the helper (allowed_origins)
