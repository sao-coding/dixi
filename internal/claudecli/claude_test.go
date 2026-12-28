package claudecli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// after 是旗標後面的那個值。
func after(a []string, flag string) (string, bool) {
	i := slices.Index(a, flag)
	if i < 0 || i+1 >= len(a) {
		return "", false
	}
	return a[i+1], true
}

func TestArgs(t *testing.T) {
	for _, web := range []bool{false, true} {
		a := Args("sonnet", web)
		tools, ok := after(a, "--tools")
		allowed, has := after(a, "--allowedTools")
		if web {
			if tools != "WebFetch,WebSearch" || allowed != "WebFetch,WebSearch" {
				t.Errorf("只讀網頁：--tools %q、--allowedTools %q", tools, allowed)
			}
		} else if !ok || tools != "" || has {
			t.Errorf("不開工具：--tools %q（有給 %v）、有 --allowedTools %v", tools, ok, has)
		}
		for _, f := range []string{"-p", "--safe-mode", "--strict-mcp-config", "--disable-slash-commands", "--no-session-persistence", "--include-partial-messages", "--verbose"} {
			if !slices.Contains(a, f) {
				t.Errorf("少了 %s", f)
			}
		}
		for f, want := range map[string]string{"--model": "sonnet", "--setting-sources": "", "--permission-mode": "dontAsk", "--input-format": "stream-json", "--output-format": "stream-json"} {
			if got, ok := after(a, f); !ok || got != want {
				t.Errorf("%s 是 %q，應該是 %q", f, got, want)
			}
		}
		if s := strings.Join(a, " "); strings.Contains(s, "dangerously") || strings.Contains(s, "bypass") || slices.Contains(a, "--bare") {
			t.Errorf("不該有的旗標：%s", s)
		}
	}
}

func TestFind(t *testing.T) {
	dir := t.TempDir()
	put := func(p ...string) string {
		f := filepath.Join(append([]string{dir}, p...)...)
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, []byte("x"), 0o755)
		return f
	}
	t.Setenv("TONE_CLAUDE", "")
	t.Setenv("PATH", "")
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("APPDATA", dir)
	if p := Find(""); p != "" {
		t.Errorf("什麼都沒裝卻找到 %s", p)
	}
	put("orca", "agent-runtimes", "claude", "2.1.99", "claude.exe")
	want := put("orca", "agent-runtimes", "claude", "2.1.100", "claude.exe")
	os.MkdirAll(filepath.Join(dir, "orca", "agent-runtimes", "claude", "2.2.0"), 0o755) // 下載到一半的空資料夾
	if p := Find(""); p != want {
		t.Errorf("要挑最新的版本：%s", p)
	}
	mine := put("mine", "claude.exe")
	if p := Find(mine); p != mine {
		t.Errorf("手動選的優先：%s", p)
	}
	if p := Find(filepath.Join(dir, "gone.exe")); p != want {
		t.Errorf("手動選的不見了就自動找：%s", p)
	}
}

func TestExplain(t *testing.T) {
	for why, want := range map[string]string{
		"Not logged in · Please run /login":            "還沒登入",
		"Claude AI usage limit reached|1760000000":     "額度用完了",
		"You've hit your limit · resets 3pm":           "額度用完了",
		"error: unknown option '--safe-mode'":          "版本太舊",
		"There's an issue with the selected model (x)": "換一個模型",
		"": "中途停止",
	} {
		if got := Explain(why).Error(); !strings.Contains(got, want) {
			t.Errorf("%q → %s", why, got)
		}
	}
}
