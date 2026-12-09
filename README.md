# 独自ドメイン送信 for Gmail / Custom Domain Sender for Gmail v0.2.0

Gmailの作成画面から、レンタルサーバーのSMTP経由で独自ドメインのアドレスを送信元にしてメールを送るChrome拡張機能です。表示言語は日本語／英語に対応しています。

A Chrome extension that sends mail from the Gmail compose window using your own domain address as the From address, via your rental server's SMTP. The UI is available in Japanese and English.

## ドキュメント / Documentation

- [日本語版 README](README.ja.md) — インストール、設定、使い方、トラブルシューティング、制限事項、langファイル仕様
- [English README](README.en.md) — installation, setup, usage, troubleshooting, limitations, and the .lang file format

## 注意点 / Notes

- 補助exeはコード署名なしのため、SmartScreen警告が出る場合があります。拡張はストア外配布でデベロッパーモードでの読み込みが必要です。manifestの公開鍵により、誰が入れても拡張IDは同じになります
- The helper exe is not code-signed, so SmartScreen may warn. The extension is distributed outside the Chrome Web Store and must be loaded in Developer mode. The public key in the manifest makes the extension ID the same for everyone
