package main

// Localization for helper messages. Strings come from .lang files
// (key=value, # comments, {0} placeholders, \n \r \t \\ escapes), the
// same format the extension uses. The ja-JP / en-US files are embedded
// at build time from the single source in ../lang (copied into langdata/
// by build.sh) so messages work even if no external file is present; a
// lang/<code>.lang file next to the executable (placed there by
// install.bat) overrides the embedded copy, which is how new languages
// are added. Missing keys fall back to en-US, then to the key itself.

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

//go:embed langdata/*.lang
var embeddedLang embed.FS

const fallbackLang = "en-US"

type localizer struct {
	code     string
	dict     map[string]string
	fallback map[string]string
}

func parseLangText(text string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		eq := strings.Index(line, "=")
		if eq < 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		if key == "" {
			continue
		}
		out[key] = unescapeLangValue(strings.TrimSpace(line[eq+1:]))
	}
	return out
}

func unescapeLangValue(v string) string {
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		if v[i] == '\\' && i+1 < len(v) {
			switch v[i+1] {
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			case 'r':
				b.WriteByte('\r')
				i++
				continue
			case 't':
				b.WriteByte('\t')
				i++
				continue
			case '\\':
				b.WriteByte('\\')
				i++
				continue
			}
		}
		b.WriteByte(v[i])
	}
	return b.String()
}

func formatLang(template string, args []interface{}) string {
	var b strings.Builder
	for i := 0; i < len(template); i++ {
		if template[i] == '{' {
			if end := strings.IndexByte(template[i:], '}'); end > 1 {
				if n, err := strconv.Atoi(template[i+1 : i+end]); err == nil && n < len(args) {
					fmt.Fprintf(&b, "%v", args[n])
					i += end
					continue
				}
			}
		}
		b.WriteByte(template[i])
	}
	return b.String()
}

// langSearchDirs lists directories that may contain lang/<code>.lang,
// most specific first. GCF_LANG_DIR overrides everything (used in tests).
func langSearchDirs() []string {
	var dirs []string
	if d := os.Getenv("GCF_LANG_DIR"); d != "" {
		dirs = append(dirs, d)
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		dirs = append(dirs, filepath.Join(dir, "lang"), filepath.Join(dir, "..", "lang"))
	}
	if cwd, err := os.Getwd(); err == nil {
		dirs = append(dirs, filepath.Join(cwd, "lang"), filepath.Join(cwd, "..", "lang"))
	}
	return dirs
}

func loadLangDict(code string) map[string]string {
	for _, dir := range langSearchDirs() {
		data, err := os.ReadFile(filepath.Join(dir, code+".lang"))
		if err == nil {
			return parseLangText(string(data))
		}
	}
	if data, err := embeddedLang.ReadFile("langdata/" + code + ".lang"); err == nil {
		return parseLangText(string(data))
	}
	return map[string]string{}
}

// newLocalizer builds a localizer for a language code such as "ja-JP".
// An empty or unknown code falls back to en-US strings.
func newLocalizer(code string) *localizer {
	if code == "" {
		code = fallbackLang
	}
	// Only allow plain file-name characters in the code.
	if strings.ContainsAny(code, `/\`) || strings.Contains(code, "..") {
		code = fallbackLang
	}
	return &localizer{
		code:     code,
		dict:     loadLangDict(code),
		fallback: loadLangDict(fallbackLang),
	}
}

func (l *localizer) t(key string, args ...interface{}) string {
	template, ok := l.dict[key]
	if !ok {
		template, ok = l.fallback[key]
	}
	if !ok {
		template = key
	}
	return formatLang(template, args)
}

func (l *localizer) errf(key string, args ...interface{}) error {
	return fmt.Errorf("%s", l.t(key, args...))
}
