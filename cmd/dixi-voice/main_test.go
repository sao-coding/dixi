package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/voice"
)

func makePackData(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	pairs := []tone.Pair{
		{
			ID:       "p1",
			Relation: chat.Friend,
			T:        1700000001000,
			Context:  []tone.Turn{{Me: false, Msgs: []string{"今晚要吃什麼晚餐"}}},
			Reply:    []string{"隨便啊都可以", "你決定就好"},
		},
		{
			ID:       "p2",
			Relation: chat.Friend,
			T:        1700000002000,
			Context:  []tone.Turn{{Me: false, Msgs: []string{"明天幾點要出門"}}},
			Reply:    []string{"大概九點吧"},
		},
		{
			ID:       "p3",
			Relation: chat.Friend,
			T:        1700000003000,
			Context:  []tone.Turn{{Me: false, Msgs: []string{"這週五要不要去看電影"}}},
			Reply:    []string{"這禮拜五可能沒辦法我要加班到很晚"},
		},
		{
			ID:       "p4",
			Relation: chat.Family,
			T:        1700000004000,
			Context:  []tone.Turn{{Me: false, Msgs: []string{"回家記得買牛奶"}}},
			Reply:    []string{"好 下班買"},
		},
		{
			ID:       "p5",
			Relation: chat.Friend,
			T:        1700000005000,
			Context:  []tone.Turn{{Me: false, Msgs: []string{"剛才那場比賽太誇張了"}}},
			Reply:    []string{"真的 超扯的啦"},
		},
	}
	var exBuf bytes.Buffer
	if err := voice.WritePackExchanges(&exBuf, pairs, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "exchanges.jsonl"), exBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	sh := tone.ShapeOf(pairs)
	shBytes, err := json.MarshalIndent(sh, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "shape.json"), shBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	st := voice.PackStyle{
		Lang:  "zh-Hant",
		Mine:  500,
		Avoid: []string{"原來如此", "～"},
		Style: &tone.Style{
			Msgs:  500,
			Sents: 100,
			Marks: map[string]float64{"。": 0, "，": 0},
		},
	}
	stBytes, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "style.json"), stBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestContextCommand(t *testing.T) {
	data := makePackData(t)
	var out, errBuf bytes.Buffer
	code := run([]string{"context", "--data", data, "--they", "今晚想吃什麼晚餐", "--rel", "friend", "--near", "2", "--plain", "2"}, strings.NewReader(""), &out, &errBuf)
	if code != 0 {
		t.Fatalf("context 失敗 code=%d stderr=%s", code, errBuf.String())
	}
	got := out.String()
	for _, want := range []string{"相近的往來：", "隨便啊都可以", "平常的往來：", "這次最多"} {
		if !strings.Contains(got, want) {
			t.Errorf("context 輸出缺少 %q：\n%s", want, got)
		}
	}

	// JSON 模式也能正常拿到上限和往來
	out.Reset()
	errBuf.Reset()
	code = run([]string{"context", "--data", data, "--they", "今晚想吃什麼晚餐", "--rel", "friend", "--json"}, strings.NewReader(""), &out, &errBuf)
	if code != 0 {
		t.Fatalf("context --json 失敗 code=%d stderr=%s", code, errBuf.String())
	}
	var payload struct {
		Near  []map[string]any `json:"near"`
		Plain []map[string]any `json:"plain"`
		Cap   tone.Cap         `json:"cap"`
		Note  string           `json:"note"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("JSON 解析失敗：%v\n%s", err, out.String())
	}
	if len(payload.Near) == 0 || payload.Cap.Lines <= 0 || payload.Cap.Chars <= 0 {
		t.Errorf("JSON 結果不完整：near=%d cap=%+v", len(payload.Near), payload.Cap)
	}
}

func TestTidyCommand(t *testing.T) {
	data := makePackData(t)

	// 聊天模式：拿掉外層引號、AI 開頭詞、句尾句號和波浪號
	var out, errBuf bytes.Buffer
	code := run([]string{"tidy", "--data", data}, strings.NewReader("「原來如此，我知道了～。」\n"), &out, &errBuf)
	if code != 0 {
		t.Fatalf("tidy 失敗 code=%d stderr=%s", code, errBuf.String())
	}
	if got := strings.TrimSpace(out.String()); got != "我知道了" {
		t.Errorf("聊天收尾結果不對：得到 %q，預期 %q", got, "我知道了")
	}

	// 文章模式：保留分段和句尾句號
	out.Reset()
	errBuf.Reset()
	code = run([]string{"tidy", "--prose", "--data", data}, strings.NewReader("原來如此，第一段在這裡。\n\n第二段也在這裡。\n"), &out, &errBuf)
	if code != 0 {
		t.Fatalf("tidy --prose 失敗 code=%d stderr=%s", code, errBuf.String())
	}
	got := strings.TrimSpace(out.String())
	if !strings.Contains(got, "第一段在這裡。") || !strings.Contains(got, "\n\n第二段也在這裡。") {
		t.Errorf("文章模式不該刪句號或合併分段：%q", got)
	}
}

func TestCheckCommand(t *testing.T) {
	data := makePackData(t)

	// 正常回覆：過關
	var out, errBuf bytes.Buffer
	code := run([]string{"check", "--data", data, "--lines", "2", "--chars", "20"}, strings.NewReader("好啊\n晚點再約\n"), &out, &errBuf)
	if code != 0 {
		t.Fatalf("正常回覆應該過關，code=%d out=%s err=%s", code, out.String(), errBuf.String())
	}

	// 超過則數：回傳非 0
	out.Reset()
	code = run([]string{"check", "--data", data, "--lines", "1", "--chars", "50"}, strings.NewReader("第一則\n第二則\n"), &out, &errBuf)
	if code == 0 || !strings.Contains(out.String(), "則數超過上限") {
		t.Errorf("超過則數應該回傳非 0 並提醒，code=%d out=%s", code, out.String())
	}

	// 超過字數：回傳非 0
	out.Reset()
	code = run([]string{"check", "--data", data, "--lines", "5", "--chars", "4"}, strings.NewReader("這句話明顯超過四個字\n"), &out, &errBuf)
	if code == 0 || !strings.Contains(out.String(), "字數超過上限") {
		t.Errorf("超過字數應該回傳非 0 並提醒，code=%d out=%s", code, out.String())
	}

	// 照抄長原話：回傳非 0
	out.Reset()
	code = run([]string{"check", "--data", data, "--lines", "5", "--chars", "50"}, strings.NewReader("這禮拜五可能沒辦法我要加班到很晚\n"), &out, &errBuf)
	if code == 0 || !strings.Contains(out.String(), "連續重疊") {
		t.Errorf("照抄原話應該回傳非 0 並提醒，code=%d out=%s", code, out.String())
	}

	// 短常用語（少於 6 字）：不誤報照抄
	out.Reset()
	code = run([]string{"check", "--data", data, "--lines", "5", "--chars", "50"}, strings.NewReader("好的\n"), &out, &errBuf)
	if code != 0 {
		t.Errorf("短常用語不該被當成照抄，code=%d out=%s", code, out.String())
	}

	// 用 --they 跟 context 抽同一張上限
	out.Reset()
	code = run([]string{"context", "--data", data, "--they", "今晚想吃什麼晚餐", "--rel", "friend", "--json"}, strings.NewReader(""), &out, &errBuf)
	if code != 0 {
		t.Fatal("context 失敗")
	}
	var ctxRes struct {
		Cap tone.Cap `json:"cap"`
	}
	if err := json.Unmarshal(out.Bytes(), &ctxRes); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	code = run([]string{"check", "--data", data, "--they", "今晚想吃什麼晚餐", "--rel", "friend", "--json"}, strings.NewReader("嗯\n"), &out, &errBuf)
	if code != 0 {
		t.Fatalf("check --they 應該過關，code=%d out=%s", code, out.String())
	}
	var chkRes voice.CheckResult
	if err := json.Unmarshal(out.Bytes(), &chkRes); err != nil {
		t.Fatal(err)
	}
	if chkRes.Cap != ctxRes.Cap {
		t.Errorf("check 抽到的上限 %+v 跟 context %+v 不一樣", chkRes.Cap, ctxRes.Cap)
	}

	// 不認得的指令：回傳 2
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"nope"}, strings.NewReader(""), &out, &errBuf); code != 2 {
		t.Errorf("不認得指令應該回傳 2，得到 %d", code)
	}
}
