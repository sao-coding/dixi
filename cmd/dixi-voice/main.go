// dixi-voice 是跟著匯出資料夾一起帶走的小程式：
// 回覆前找參考原話與長度上限（context）、寫完後收尾（tidy）、檢查有沒有超過上限或照抄（check）。
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"dixi/internal/tone"
	"dixi/internal/voice"
)

const usage = `用法：dixi-voice <指令> [參數]

指令：
  context --they "<對方的話>" [--rel 關係] [--near 3] [--plain 2] [--lines N --chars M] [--data 資料夾] [--json]
      輸入對方說的話和關係，印出相近＋平常的參考原話和這次的長度上限。沒給 --they 時改從標準輸入讀。

  tidy [--prose] [--data 資料夾] [檔案]
      讀寫好的回覆（檔案或標準輸入），照習慣收尾。--prose 是文章模式。

  check [--they "<對方的話>"] [--rel 關係] [--lines N] [--chars M] [--data 資料夾] [--json] [檔案]
      檢查回覆（檔案或標準輸入）有沒有超過上限、有沒有照抄學習原話。
      有問題就印出提醒並回傳非 0。

關係代號：friend（朋友）、family（家人）、partner（另一半）、work（同事長輩）；不填就不限。
預設會找執行檔上一層的 data/ 資料夾，也可以用 --data 指定。
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, in io.Reader, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(errOut, usage)
		return 2
	}
	cmd, rest := args[0], args[1:]
	var err error
	var code int
	switch cmd {
	case "context":
		code, err = cmdContext(rest, in, out, errOut)
	case "tidy":
		code, err = cmdTidy(rest, in, out, errOut)
	case "check":
		code, err = cmdCheck(rest, in, out, errOut)
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return 0
	default:
		fmt.Fprintf(errOut, "不認得指令「%s」。\n\n%s", cmd, usage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(errOut, "錯誤："+err.Error())
		if code == 0 {
			code = 1
		}
	}
	return code
}

func defaultDataDir() string {
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		dir := filepath.Dir(exe)
		for _, cand := range []string{
			filepath.Join(dir, "..", "data"),
			filepath.Join(dir, "data"),
		} {
			if info, err := os.Stat(cand); err == nil && info.IsDir() {
				return cand
			}
		}
	}
	return "data"
}

func resolveDataDir(flagVal string) string {
	if strings.TrimSpace(flagVal) != "" {
		return flagVal
	}
	return defaultDataDir()
}

func readInput(args []string, in io.Reader) (string, error) {
	if len(args) > 0 && args[0] != "-" {
		b, err := os.ReadFile(args[0])
		if err != nil {
			return "", fmt.Errorf("讀不了「%s」：%w", args[0], err)
		}
		return string(b), nil
	}
	b, err := io.ReadAll(in)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func cmdContext(args []string, in io.Reader, out, errOut io.Writer) (int, error) {
	fs := flag.NewFlagSet("context", flag.ContinueOnError)
	fs.SetOutput(errOut)
	they := fs.String("they", "", "對方說的那句話")
	rel := fs.String("rel", "", "對方關係（friend/family/partner/work）")
	near := fs.Int("near", 3, "要找幾則相近往來")
	plain := fs.Int("plain", 2, "要混幾則隨機平淡往來")
	lines := fs.Int("lines", 0, "手動指定則數上限（要跟 --chars 一起用）")
	chars := fs.Int("chars", 0, "手動指定字數上限（要跟 --lines 一起用）")
	data := fs.String("data", "", "data 資料夾位置")
	asJSON := fs.Bool("json", false, "用 JSON 輸出")
	if err := fs.Parse(args); err != nil {
		return 2, err
	}
	q := strings.TrimSpace(*they)
	if q == "" {
		if len(fs.Args()) > 0 {
			q = strings.TrimSpace(strings.Join(fs.Args(), " "))
		} else {
			b, err := io.ReadAll(in)
			if err != nil {
				return 1, err
			}
			q = strings.TrimSpace(string(b))
		}
	}
	if q == "" {
		return 2, errors.New("請用 --they 或標準輸入給對方說的話")
	}

	dir := resolveDataDir(*data)
	pairs, err := voice.LoadPackExchanges(filepath.Join(dir, "exchanges.jsonl"))
	if err != nil {
		return 1, fmt.Errorf("讀不了 exchanges.jsonl：%w", err)
	}
	var st voice.PackStyle
	if s, err := voice.LoadPackStyle(filepath.Join(dir, "style.json")); err == nil {
		st = s
	} else if !voice.IsNotExist(err) {
		return 1, err
	}
	var cap tone.Cap
	if *lines > 0 && *chars > 0 {
		cap = tone.Cap{Lines: *lines, Chars: *chars}
	} else {
		if sh, err := voice.LoadPackShape(filepath.Join(dir, "shape.json")); err == nil {
			cap = sh.Draw(*rel, voice.Seed(q))
		} else if !voice.IsNotExist(err) {
			return 1, err
		}
	}

	idx := voice.NewIndex(pairs)
	like, calm := idx.MixSplit(q, *rel, *near, *plain, voice.Seed(q))

	if *asJSON {
		enc := json.NewEncoder(out)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		payload := map[string]any{
			"near":  compactPairs(like),
			"plain": compactPairs(calm),
			"cap":   cap,
			"note":  strings.TrimSpace(voice.CapNote(cap, st.Lang)),
		}
		return 0, enc.Encode(payload)
	}

	var b strings.Builder
	b.WriteString(voice.RecallText(like, calm, nil))
	if note := strings.TrimSpace(voice.CapNote(cap, st.Lang)); note != "" {
		b.WriteString(note)
		b.WriteByte('\n')
	}
	_, err = io.WriteString(out, b.String())
	return 0, err
}

func compactPairs(ps []tone.Pair) []map[string]any {
	out := make([]map[string]any, 0, len(ps))
	for _, p := range ps {
		var they []string
		if len(p.Context) > 0 {
			they = p.Context[len(p.Context)-1].Msgs
		}
		out = append(out, map[string]any{
			"id":       p.ID,
			"relation": p.Relation,
			"t":        p.T,
			"they":     they,
			"reply":    p.Reply,
		})
	}
	return out
}

func cmdTidy(args []string, in io.Reader, out, errOut io.Writer) (int, error) {
	fs := flag.NewFlagSet("tidy", flag.ContinueOnError)
	fs.SetOutput(errOut)
	prose := fs.Bool("prose", false, "文章模式：保留分段、不刪句尾標點")
	data := fs.String("data", "", "data 資料夾位置")
	if err := fs.Parse(args); err != nil {
		return 2, err
	}
	raw, err := readInput(fs.Args(), in)
	if err != nil {
		return 1, err
	}
	dir := resolveDataDir(*data)
	var st voice.PackStyle
	if s, err := voice.LoadPackStyle(filepath.Join(dir, "style.json")); err == nil {
		st = s
	} else if !voice.IsNotExist(err) {
		return 1, err
	}
	res := voice.Tidy(raw, st.Style, st.Avoid, st.Lang, !*prose)
	if res != "" {
		res += "\n"
	}
	_, err = io.WriteString(out, res)
	return 0, err
}

func cmdCheck(args []string, in io.Reader, out, errOut io.Writer) (int, error) {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(errOut)
	they := fs.String("they", "", "對方說的那句話（沒指定上限時用來跟 context 抽出同一張上限）")
	rel := fs.String("rel", "", "對方關係（friend/family/partner/work）")
	lines := fs.Int("lines", 0, "手動指定則數上限")
	chars := fs.Int("chars", 0, "手動指定字數上限")
	data := fs.String("data", "", "data 資料夾位置")
	asJSON := fs.Bool("json", false, "用 JSON 輸出")
	if err := fs.Parse(args); err != nil {
		return 2, err
	}
	raw, err := readInput(fs.Args(), in)
	if err != nil {
		return 1, err
	}
	dir := resolveDataDir(*data)
	pairs, err := voice.LoadPackExchanges(filepath.Join(dir, "exchanges.jsonl"))
	if err != nil && !voice.IsNotExist(err) {
		return 1, fmt.Errorf("讀不了 exchanges.jsonl：%w", err)
	}
	var cap tone.Cap
	if *lines > 0 || *chars > 0 {
		cap = tone.Cap{Lines: *lines, Chars: *chars}
	} else if q := strings.TrimSpace(*they); q != "" {
		if sh, err := voice.LoadPackShape(filepath.Join(dir, "shape.json")); err == nil {
			cap = sh.Draw(*rel, voice.Seed(q))
		} else if !voice.IsNotExist(err) {
			return 1, err
		}
	}

	res := voice.CheckReply(raw, cap, pairs)
	if *asJSON {
		enc := json.NewEncoder(out)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(res); err != nil {
			return 1, err
		}
		if !res.OK() {
			return 1, nil
		}
		return 0, nil
	}
	if res.OK() {
		fmt.Fprintf(out, "檢查通過（%d 則，共 %d 個字）。\n", res.Lines, res.Chars)
		return 0, nil
	}
	for _, w := range res.Warnings {
		fmt.Fprintln(out, "提醒："+w)
	}
	return 1, nil
}
