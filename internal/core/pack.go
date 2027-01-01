package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/voice"
)

// PackInfo 是匯出語氣分身資料夾後的摘要。
type PackInfo struct {
	Dir       string
	Exchanges int
	Cards     int
	Bins      int
}

// PackBinTargets 是打包時會放進 bin/ 的平台清單。
var PackBinTargets = [][2]string{
	{"windows", "amd64"},
	{"windows", "arm64"},
	{"linux", "amd64"},
	{"linux", "arm64"},
	{"darwin", "amd64"},
	{"darwin", "arm64"},
}

// PackBinName 回傳某個平台的 dixi-voice 檔名。
func PackBinName(goos, goarch string) string {
	name := "dixi-voice-" + goos + "-" + goarch
	if goos == "windows" {
		name += ".exe"
	}
	return name
}

// PackBinDir 回傳 Dixi 旁邊預先編好的 dixi-voice 資料夾。測試可以換掉它。
var PackBinDir = defaultPackBinDir

func defaultPackBinDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	dir := filepath.Join(filepath.Dir(exe), "dixi-voice-bin")
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		return dir
	}
	return ""
}

type packExtras struct {
	cards    []voice.Card
	contrast string
	hypos    []string
}

// readPackExtras 從 State 讀取錯誤卡、對比筆記和驗證過的假設，全部套用使用者指定的遮字。
func readPackExtras(s *State, ms []chat.Mask) packExtras {
	var out packExtras
	if s == nil {
		return out
	}
	out.contrast = strings.TrimSpace(chat.ApplyMasks(s.Contrast, ms))
	for _, h := range s.Hypos {
		if t := strings.TrimSpace(chat.ApplyMasks(h, ms)); t != "" {
			out.hypos = append(out.hypos, t)
		}
	}
	for _, raw := range s.Cards {
		c := voice.Card{
			They:  maskLines(raw.They, ms),
			Guess: maskLines(raw.Guess, ms),
			Real:  maskLines(raw.Real, ms),
			Why:   strings.TrimSpace(chat.ApplyMasks(raw.Why, ms)),
		}
		if len(c.They) > 0 || len(c.Guess) > 0 || len(c.Real) > 0 || c.Why != "" {
			out.cards = append(out.cards, c)
		}
	}
	return out
}

func maskLines(lines []string, ms []chat.Mask) []string {
	var out []string
	for _, s := range lines {
		if t := strings.TrimSpace(chat.ApplyMasks(s, ms)); t != "" {
			out = append(out, t)
		}
	}
	return out
}

const packPrivacyNote = "提醒：這個資料夾裡的 `data/exchanges.jsonl` 是原始聊天紀錄，裡面有朋友說過的話。分享給別人之前，請自己先留意並確認哪些內容不能外流。"

// ExportPack 匯出完整的語氣分身資料夾：
// SKILL.md、AGENTS.md、system-prompt.md、data/（學習往來、兩端判定、形狀表、全部錯誤卡），
// 以及 bin/（如果 Dixi 旁邊找得到預先編好的 dixi-voice 執行檔）。
func (c *Core) ExportPack(s *State, dir string) (PackInfo, error) {
	if s == nil || s.Skill == "" {
		return PackInfo{}, errors.New("還沒有做出成品。")
	}
	info := PackInfo{Dir: dir}
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return info, fmt.Errorf("建不了資料夾：%w", err)
	}

	// 只拿學習用往來（train），不碰驗證或考試那兩份。
	var train []tone.Pair
	var shape tone.Shape
	c.data.Lock()
	err := c.pairs(s)
	if err == nil {
		train = slices.Clone(c.pool.train)
		if !c.pool.hasShape {
			c.pool.shape = tone.ShapeOf(c.pool.train)
			c.pool.hasShape = true
		}
		shape = c.pool.shape
	}
	c.data.Unlock()
	if err != nil {
		return info, err
	}

	// 寫出 data/exchanges.jsonl
	exPath := filepath.Join(dataDir, "exchanges.jsonl")
	if err := toFile(exPath, func(w io.Writer) error {
		return voice.WritePackExchanges(w, train, s.Masks)
	}); err != nil {
		return info, err
	}
	info.Exchanges = len(train)

	// 寫出 data/style.json
	st := buildPackStyle(s)
	if err := writePackJSON(filepath.Join(dataDir, "style.json"), st); err != nil {
		return info, err
	}

	// 寫出 data/shape.json
	if err := writePackJSON(filepath.Join(dataDir, "shape.json"), shape); err != nil {
		return info, err
	}

	// 讀取錯誤卡和對比筆記（如果有）
	extras := readPackExtras(s, s.Masks)
	info.Cards = len(extras.cards)
	if err := os.WriteFile(filepath.Join(dataDir, "errors.md"), []byte(buildErrorsMD(extras)), 0o644); err != nil {
		return info, fmt.Errorf("存不了 errors.md：%w", err)
	}

	// 複製 bin/（找不到就跳過，並在 SKILL.md／AGENTS.md 註明）
	info.Bins = copyPackBins(filepath.Join(dir, "bin"))

	// 寫出 SKILL.md、AGENTS.md、system-prompt.md
	maskedSkill := chat.ApplyMasks(s.Skill, s.Masks)
	skillMD := buildPackSkillMD(maskedSkill, extras, info.Bins > 0)
	agentsMD := buildPackAgentsMD(maskedSkill, extras, info.Bins > 0)
	sysPromptMD := buildPackSystemPromptMD(maskedSkill, s.Examples(), s.Masks, extras)

	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillMD), 0o644); err != nil {
		return info, fmt.Errorf("存不了 SKILL.md：%w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(agentsMD), 0o644); err != nil {
		return info, fmt.Errorf("存不了 AGENTS.md：%w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "system-prompt.md"), []byte(sysPromptMD), 0o644); err != nil {
		return info, fmt.Errorf("存不了 system-prompt.md：%w", err)
	}
	return info, nil
}

func buildPackStyle(s *State) voice.PackStyle {
	langID := s.WritingLang()
	if langID == "" {
		langID = "zh-Hant"
	}
	out := voice.PackStyle{Lang: langID}
	if s.Result != nil {
		out.Mine = s.Result.Profile.Mine
		out.People = s.Result.Profile.People
		out.Ends = slices.Clone(s.Result.Profile.Ends)
		if s.Result.Writing.Style.Msgs > 0 {
			st := s.Result.Writing.Style
			out.Style = &st
		}
	}
	for _, w := range s.AvoidWords() {
		if m := strings.TrimSpace(chat.ApplyMasks(w, s.Masks)); m != "" {
			out.Avoid = append(out.Avoid, m)
		}
	}
	return out
}

func writePackJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return fmt.Errorf("存不了 %s：%w", filepath.Base(path), err)
	}
	return nil
}

func copyPackBins(dstDir string) int {
	srcDir := ""
	if PackBinDir != nil {
		srcDir = PackBinDir()
	}
	if srcDir == "" {
		return 0
	}
	copied := 0
	for _, t := range PackBinTargets {
		name := PackBinName(t[0], t[1])
		src := filepath.Join(srcDir, name)
		st, err := os.Stat(src)
		if err != nil || st.IsDir() {
			continue
		}
		if err := os.MkdirAll(dstDir, 0o755); err != nil {
			break
		}
		if err := copyBinFile(src, filepath.Join(dstDir, name)); err != nil {
			continue
		}
		copied++
	}
	return copied
}

func copyBinFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func splitSkillFrontmatter(skill string) (front, body string) {
	skill = strings.TrimSpace(strings.ReplaceAll(skill, "\r\n", "\n"))
	if rest, ok := strings.CutPrefix(skill, "---\n"); ok {
		if head, tail, ok := strings.Cut(rest, "\n---"); ok {
			return strings.TrimSpace(head), strings.TrimSpace(tail)
		}
	}
	return "", skill
}

func extractImitateNotice(body string) (notice, rest string) {
	if strings.HasPrefix(body, "> 這份檔案模仿的是") {
		if line, tail, ok := strings.Cut(body, "\n"); ok {
			return strings.TrimSpace(line), strings.TrimSpace(tail)
		}
		return strings.TrimSpace(body), ""
	}
	return "", body
}

func buildPackGuide(hasBin bool) string {
	var b strings.Builder
	b.WriteString("## 什麼時候用、怎麼用\n\n")
	b.WriteString("需要用本人的語氣回聊天訊息（或幫他代筆）時使用這份說明。\n\n")
	if hasBin {
		b.WriteString("回覆前請先執行 `bin/` 裡的小程式（依你的系統挑一個：`dixi-voice-windows-amd64.exe`、`dixi-voice-windows-arm64.exe`、`dixi-voice-linux-amd64`、`dixi-voice-linux-arm64`、`dixi-voice-darwin-amd64`、`dixi-voice-darwin-arm64`）：\n\n")
		b.WriteString("1. **回覆前**拿參考原話和這次的長度上限：\n")
		b.WriteString("   ```\n")
		b.WriteString("   ./bin/<執行檔> context --they \"對方說的話\" --rel friend\n")
		b.WriteString("   ```\n")
		b.WriteString("   （關係代號：`friend` 朋友、`family` 家人、`partner` 另一半、`work` 同事長輩；不填就不限。）\n")
		b.WriteString("2. **寫完後**做不會改意思的收尾（文章模式加 `--prose`）：\n")
		b.WriteString("   ```\n")
		b.WriteString("   ./bin/<執行檔> tidy\n")
		b.WriteString("   ```\n")
		b.WriteString("3. **送出前**檢查有沒有超過上限或照抄原話（回傳非 0 就照提醒改短或換說法）：\n")
		b.WriteString("   ```\n")
		b.WriteString("   ./bin/<執行檔> check --they \"對方說的話\" --rel friend\n")
		b.WriteString("   ```\n")
		b.WriteString("\n也可以把文字用標準輸入管線餵給 `tidy` 和 `check`；小程式會自動讀取旁邊的 `data/`。\n")
	} else {
		b.WriteString("這次匯出時沒有找到旁邊的 `dixi-voice` 執行檔，所以資料夾裡沒有 `bin/`；**目前只能照底下的文字規則和範例使用**，沒有自動抽參考原話、收尾和檢查的功能。\n")
	}
	b.WriteString("\n資料夾內容：`data/exchanges.jsonl`（學習用往來）、`data/style.json`（兩端判定）、`data/shape.json`（回覆長短和則數分布）、`data/errors.md`（全部錯誤卡）、`system-prompt.md`（給不能跑程式的聊天介面貼上用）。\n")
	return b.String()
}

func formatCardLines(cards []voice.Card, limit int) string {
	if len(cards) == 0 {
		return ""
	}
	if limit > 0 && len(cards) > limit {
		cards = cards[:limit]
	}
	var b strings.Builder
	for i, c := range cards {
		fmt.Fprintf(&b, "### 錯誤卡 %d\n\n", i+1)
		if len(c.They) > 0 {
			b.WriteString("- 對方：" + strings.Join(c.They, "／") + "\n")
		}
		if len(c.Guess) > 0 {
			b.WriteString("- 容易講成（不要這樣）：" + strings.Join(c.Guess, "／") + "\n")
		}
		if len(c.Real) > 0 {
			b.WriteString("- 本人會說：" + strings.Join(c.Real, "／") + "\n")
		}
		if c.Why != "" {
			b.WriteString("- 原因：" + c.Why + "\n")
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func buildContrastSection(extras packExtras) string {
	if extras.contrast == "" && len(extras.hypos) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## 對比筆記\n\n")
	if extras.contrast != "" {
		b.WriteString(extras.contrast + "\n\n")
	}
	if len(extras.hypos) > 0 {
		for _, h := range extras.hypos {
			b.WriteString("- " + h + "\n")
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func buildErrorsMD(extras packExtras) string {
	var b strings.Builder
	b.WriteString("# 錯誤卡\n\n")
	b.WriteString("> " + packPrivacyNote + "\n\n")
	if len(extras.cards) == 0 && extras.contrast == "" && len(extras.hypos) == 0 {
		b.WriteString("目前還沒有累積錯誤卡。之後在 Dixi 裡猜題、對比或糾正回覆，重匯出就會出現在這裡。\n")
		return b.String()
	}
	if sec := buildContrastSection(extras); sec != "" {
		b.WriteString(sec)
	}
	if len(extras.cards) > 0 {
		b.WriteString(formatCardLines(extras.cards, 0))
	}
	return b.String()
}

func buildPackBody(maskedSkill string, extras packExtras, hasBin bool) (front, notice, body string) {
	front, rawBody := splitSkillFrontmatter(maskedSkill)
	notice, _ = extractImitateNotice(rawBody)
	styleCard := strings.TrimSpace(voice.SystemPrompt(maskedSkill))
	if notice != "" {
		_, styleCard = extractImitateNotice(styleCard)
	}

	var b strings.Builder
	if notice != "" {
		b.WriteString(notice + "\n\n")
	}
	b.WriteString("> " + packPrivacyNote + "\n\n")
	b.WriteString(buildPackGuide(hasBin))
	b.WriteString("\n---\n\n")
	b.WriteString(styleCard + "\n")
	if sec := buildContrastSection(extras); sec != "" {
		b.WriteString("\n" + sec)
	}
	if len(extras.cards) > 0 {
		const maxShown = 5
		b.WriteString("\n## 常見錯誤卡（節錄）\n\n")
		b.WriteString(formatCardLines(extras.cards, maxShown))
		if len(extras.cards) > maxShown {
			fmt.Fprintf(&b, "（完整 %d 張錯誤卡請看 `data/errors.md`。）\n", len(extras.cards))
		}
	}
	return front, notice, strings.TrimSpace(b.String()) + "\n"
}

func buildPackSkillMD(maskedSkill string, extras packExtras, hasBin bool) string {
	front, _, body := buildPackBody(maskedSkill, extras, hasBin)
	if front == "" {
		front = "name: my-tone\ndescription: 用本人的語氣回聊天訊息"
	}
	return "---\n" + front + "\n---\n\n" + body
}

func buildPackAgentsMD(maskedSkill string, extras packExtras, hasBin bool) string {
	_, _, body := buildPackBody(maskedSkill, extras, hasBin)
	return "# 語氣分身使用說明\n\n" + body
}

var exampleHeadingRE = regexp.MustCompile(`(?im)^#+[ \t]*(?:(?:固定)?(?:範例|范例|示例)|examples?\b)`)

func buildPackSystemPromptMD(maskedSkill string, examples []tone.Pair, ms []chat.Mask, extras packExtras) string {
	styleCard := strings.TrimSpace(voice.SystemPrompt(maskedSkill))
	notice, styleCard := extractImitateNotice(styleCard)

	var b strings.Builder
	b.WriteString("> 這是給不能執行程式的一般聊天介面直接貼上的版本。這裡沒有附上 `data/` 裡的原始往來和小程式（`context`／`tidy`／`check`），**效果會比完整資料夾差**。\n")
	b.WriteString("> " + packPrivacyNote + "\n\n")
	if notice != "" {
		b.WriteString(notice + "\n\n")
	}
	b.WriteString(styleCard + "\n")

	if len(extras.cards) > 0 {
		const maxCards = 8
		b.WriteString("\n## 常見錯誤（不要這樣回）\n\n")
		b.WriteString(formatCardLines(extras.cards, maxCards))
	}

	if !exampleHeadingRE.MatchString(styleCard) && len(examples) > 0 {
		b.WriteString("\n## 固定範例\n\n")
		shown := 0
		for _, p := range examples {
			if len(p.Context) == 0 || len(p.Reply) == 0 {
				continue
			}
			they := make([]string, len(p.Context[len(p.Context)-1].Msgs))
			for i, m := range p.Context[len(p.Context)-1].Msgs {
				they[i] = chat.ApplyMasks(m, ms)
			}
			reply := make([]string, len(p.Reply))
			for i, m := range p.Reply {
				reply[i] = chat.ApplyMasks(m, ms)
			}
			fmt.Fprintf(&b, "對方：%s\n", strings.Join(they, "／"))
			for _, m := range reply {
				b.WriteString("> " + m + "\n")
			}
			b.WriteByte('\n')
			shown++
			if shown >= 12 {
				break
			}
		}
	}
	return strings.TrimSpace(b.String()) + "\n"
}
