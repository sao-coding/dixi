package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
	"dixi/internal/voice"
)

func newPackTestCore(t *testing.T) (*Core, *State) {
	t.Helper()
	src := t.TempDir()
	if err := tonetest.WriteFixture(src); err != nil {
		t.Fatal(err)
	}
	c, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	if _, err := c.Import([]string{src}, nil); err != nil {
		t.Fatal(err)
	}
	s := &State{
		Skill: "---\nname: my-tone\ndescription: 用我的語氣回訊息\n---\n\n# 說話方式\n\n- 常聊火鍋，講話直接〔依據：12 則〕\n\n# 不要這樣\n\n- 不要打句號\n",
		Masks: []chat.Mask{{Word: "火鍋", Label: "［某食物］"}},
	}
	if s.Result, err = c.Analyze(s); err != nil {
		t.Fatal(err)
	}
	return c, s
}

func TestExportPackContentsAndPrivacy(t *testing.T) {
	c, s := newPackTestCore(t)

	// 準備超過 5 張錯誤卡、對比筆記與假設，確認 SKILL.md 只節錄、data/errors.md 放全部，而且全部都遮字。
	s.Contrast = "別人常講火鍋，我不會主動提。"
	s.Hypos = []string{"對方講火鍋時我只回一句"}
	for i := range 7 {
		s.Cards = append(s.Cards, voice.Card{
			They:  []string{"今晚吃火鍋嗎"},
			Guess: []string{"好的，我覺得火鍋很棒！"},
			Real:  []string{"不要 我吃過了"},
			Why:   "第 " + string(rune('1'+i)) + " 張錯誤卡，提到火鍋",
		})
	}

	// 測試找不到執行檔的狀況
	oldBin := PackBinDir
	t.Cleanup(func() { PackBinDir = oldBin })
	PackBinDir = func() string { return "" }

	outNoBin := filepath.Join(t.TempDir(), "pack-no-bin")
	info, err := c.ExportPack(s, outNoBin)
	if err != nil {
		t.Fatal(err)
	}
	if info.Bins != 0 {
		t.Fatalf("沒有 bin 來源時 Bins 應該是 0，得到 %d", info.Bins)
	}
	if info.Exchanges == 0 {
		t.Fatal("Exchanges 不該是 0")
	}
	if info.Cards != 7 {
		t.Fatalf("Cards 應該是 7，得到 %d", info.Cards)
	}
	if _, err := os.Stat(filepath.Join(outNoBin, "bin")); !os.IsNotExist(err) {
		t.Fatal("找不到執行檔時不該建立 bin/ 資料夾")
	}

	read := func(dir string, parts ...string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(append([]string{dir}, parts...)...))
		if err != nil {
			t.Fatalf("讀不到 %v：%v", parts, err)
		}
		return string(b)
	}

	skillMD := read(outNoBin, "SKILL.md")
	agentsMD := read(outNoBin, "AGENTS.md")
	sysMD := read(outNoBin, "system-prompt.md")
	errorsMD := read(outNoBin, "data", "errors.md")
	exJSONL := read(outNoBin, "data", "exchanges.jsonl")
	styleRaw := read(outNoBin, "data", "style.json")
	shapeRaw := read(outNoBin, "data", "shape.json")

	// 沒有 bin 時要講清楚只能照文字用
	for name, doc := range map[string]string{"SKILL.md": skillMD, "AGENTS.md": agentsMD} {
		if !strings.Contains(doc, "只能照底下的文字規則") {
			t.Errorf("%s 沒寫清楚沒有 bin 時只能照文字用", name)
		}
		if !strings.Contains(doc, "原始聊天紀錄") || !strings.Contains(doc, "朋友說過的話") {
			t.Errorf("%s 少了隱私提醒", name)
		}
		if !strings.Contains(doc, "對比筆記") || !strings.Contains(doc, "錯誤卡 1") || strings.Contains(doc, "錯誤卡 6") {
			t.Errorf("%s 的對比筆記或錯誤卡節錄不對", name)
		}
		if !strings.Contains(doc, "data/errors.md") {
			t.Errorf("%s 沒指到 data/errors.md", name)
		}
		if strings.Contains(doc, "〔依據") {
			t.Errorf("%s 不該留著〔依據…〕", name)
		}
	}

	// system-prompt.md 開頭要說效果比較差、有隱私提醒、有固定範例和錯誤卡
	if !strings.Contains(sysMD, "效果會比完整資料夾差") {
		t.Error("system-prompt.md 開頭沒說明效果比較差")
	}
	if !strings.Contains(sysMD, "朋友說過的話") {
		t.Error("system-prompt.md 少了隱私提醒")
	}
	if !strings.Contains(sysMD, "固定範例") {
		t.Error("system-prompt.md 少了固定範例")
	}
	if !strings.Contains(sysMD, "錯誤卡 1") {
		t.Error("system-prompt.md 少了錯誤卡")
	}

	// data/errors.md 必須放全部 7 張
	for _, want := range []string{"錯誤卡 1", "錯誤卡 7", "對比筆記", "［某食物］"} {
		if !strings.Contains(errorsMD, want) {
			t.Errorf("data/errors.md 缺少 %q", want)
		}
	}

	// 遮字要套用在所有文字檔與資料檔
	for name, doc := range map[string]string{
		"SKILL.md":         skillMD,
		"AGENTS.md":        agentsMD,
		"system-prompt.md": sysMD,
		"data/errors.md":   errorsMD,
		"exchanges.jsonl":  exJSONL,
		"data/style.json":  styleRaw,
	} {
		if strings.Contains(doc, "火鍋") {
			t.Errorf("%s 沒有套用遮字，還留著「火鍋」", name)
		}
	}

	// exchanges.jsonl 只能放學習份，不能混進 valid 或 test
	loaded, err := voice.LoadPackExchanges(filepath.Join(outNoBin, "data", "exchanges.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != info.Exchanges {
		t.Fatalf("exchanges.jsonl 讀回 %d 筆，預期 %d 筆", len(loaded), info.Exchanges)
	}
	c.data.Lock()
	forbidden := map[string]bool{}
	for _, p := range c.pool.valid {
		forbidden[p.ID] = true
	}
	for _, p := range c.pool.test {
		forbidden[p.ID] = true
	}
	c.data.Unlock()
	for _, p := range loaded {
		if forbidden[p.ID] {
			t.Fatalf("exchanges.jsonl 混進了非學習往來：%s", p.ID)
		}
	}

	// style.json 與 shape.json 要能正常解析
	var st voice.PackStyle
	if err := json.Unmarshal([]byte(styleRaw), &st); err != nil {
		t.Fatalf("style.json 解析失敗：%v", err)
	}
	if st.Lang == "" || len(st.Ends) == 0 {
		t.Errorf("style.json 內容不完整：lang=%q ends=%d", st.Lang, len(st.Ends))
	}
	var sh tone.Shape
	if err := json.Unmarshal([]byte(shapeRaw), &sh); err != nil {
		t.Fatalf("shape.json 解析失敗：%v", err)
	}
	if sh.All.Total <= 0 {
		t.Errorf("shape.json all.total 應該大於 0，得到 %d", sh.All.Total)
	}
}

func TestExportPackCopiesAllSixBins(t *testing.T) {
	c, s := newPackTestCore(t)
	binSrc := t.TempDir()
	for _, tg := range PackBinTargets {
		name := PackBinName(tg[0], tg[1])
		if err := os.WriteFile(filepath.Join(binSrc, name), []byte("fake-"+name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	oldBin := PackBinDir
	t.Cleanup(func() { PackBinDir = oldBin })
	PackBinDir = func() string { return binSrc }

	out := filepath.Join(t.TempDir(), "pack-with-bin")
	info, err := c.ExportPack(s, out)
	if err != nil {
		t.Fatal(err)
	}
	if info.Bins != len(PackBinTargets) {
		t.Fatalf("應該複製 %d 個執行檔，實際 %d 個", len(PackBinTargets), info.Bins)
	}
	for _, tg := range PackBinTargets {
		name := PackBinName(tg[0], tg[1])
		b, err := os.ReadFile(filepath.Join(out, "bin", name))
		if err != nil || string(b) != "fake-"+name {
			t.Errorf("bin/%s 複製不對：%v %q", name, err, string(b))
		}
	}
	skillBytes, err := os.ReadFile(filepath.Join(out, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	skillMD := string(skillBytes)
	for _, cmd := range []string{"context --they", "tidy", "check --they"} {
		if !strings.Contains(skillMD, cmd) {
			t.Errorf("SKILL.md 缺少指令說明 %q", cmd)
		}
	}
}

func TestExportPackEmptyCardsNote(t *testing.T) {
	c, s := newPackTestCore(t)
	oldBin := PackBinDir
	t.Cleanup(func() { PackBinDir = oldBin })
	PackBinDir = func() string { return "" }

	out := filepath.Join(t.TempDir(), "pack-empty-cards")
	info, err := c.ExportPack(s, out)
	if err != nil {
		t.Fatal(err)
	}
	if info.Cards != 0 {
		t.Fatalf("Cards 應該是 0，得到 %d", info.Cards)
	}
	b, err := os.ReadFile(filepath.Join(out, "data", "errors.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "還沒有累積錯誤卡") {
		t.Errorf("沒有錯誤卡時的說明不對：%s", string(b))
	}
}

func TestExportPackRequiresSkill(t *testing.T) {
	c, s := newPackTestCore(t)
	s.Skill = ""
	if _, err := c.ExportPack(s, t.TempDir()); err == nil {
		t.Fatal("沒有成品時應該回傳錯誤")
	}
}

func TestExportPackSystemPromptNoDuplicateExamples(t *testing.T) {
	examples := []tone.Pair{
		{
			ID:      "ex1",
			Context: []tone.Turn{{Me: false, Msgs: []string{"今晚吃啥"}}},
			Reply:   []string{"隨便啊"},
		},
	}
	cases := []struct {
		name    string
		skill   string
		wantAdd bool
	}{
		{
			name:    "h1 zh-Hant",
			skill:   "---\nname: my-tone\ndescription: x\n---\n\n# 說話方式\n- 不打句號\n\n# 範例\n情境：問吃啥\n> 隨便\n",
			wantAdd: false,
		},
		{
			name:    "h2 zh-Hant",
			skill:   "---\nname: my-tone\ndescription: x\n---\n\n## 說話方式\n- 不打句號\n\n## 範例\n情境：問吃啥\n> 隨便\n",
			wantAdd: false,
		},
		{
			name:    "h1 zh-Hans 范例",
			skill:   "---\nname: my-tone\ndescription: x\n---\n\n# 范例\n情境：问吃啥\n> 随便\n",
			wantAdd: false,
		},
		{
			name:    "h2 zh-Hans 示例",
			skill:   "---\nname: my-tone\ndescription: x\n---\n\n## 示例\n情境：问吃啥\n> 随便\n",
			wantAdd: false,
		},
		{
			name:    "h1 English Examples",
			skill:   "---\nname: my-tone\ndescription: x\n---\n\n# Examples\nContext: dinner\n> whatever\n",
			wantAdd: false,
		},
		{
			name:    "h2 English lowercase example",
			skill:   "---\nname: my-tone\ndescription: x\n---\n\n## example replies\nContext: dinner\n> whatever\n",
			wantAdd: false,
		},
		{
			name:    "mention in body only should append fixed examples",
			skill:   "---\nname: my-tone\ndescription: x\n---\n\n# 說話方式\n- 下面沒有範例標題，照著回就好\n",
			wantAdd: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := buildPackSystemPromptMD(tc.skill, examples, nil, packExtras{})
			hasFixed := strings.Contains(got, "## 固定範例")
			if hasFixed != tc.wantAdd {
				t.Errorf("hasFixed=%v, want %v\n---\n%s", hasFixed, tc.wantAdd, got)
			}
		})
	}
}
