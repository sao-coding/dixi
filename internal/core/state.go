// Package core 是 Dixi 的全部功能。桌面程式和指令版都只呼叫這裡。
package core

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"dixi/internal/ai"
	"dixi/internal/chat"
	"dixi/internal/lang"
	"dixi/internal/tone"
	"dixi/internal/voice"
)

type Guess struct {
	Right bool   `json:"right"`
	By    string `json:"by,omitempty"` // me 或 friend；空的是舊資料，算「我自己」
}

// Who 是這題是誰作答的，舊資料一律算我自己。
func (g Guess) Who() string {
	if g.By == ByFriend {
		return ByFriend
	}
	return ByMe
}

// State 是一個人的語氣做到哪裡：你自己一份，模仿的每個人各一份。
type State struct {
	Target        string              `json:"target,omitempty"` // 模仿誰，空的是自己
	Name          string              `json:"name,omitempty"`   // 那個人的名字
	Paths         []string            `json:"paths"`
	Me            map[string]string   `json:"me"` // 舊版存在這裡，現在在設定裡
	Result        *tone.Result        `json:"result"`
	Masks         []chat.Mask         `json:"masks"`
	SkipPairs     map[string]bool     `json:"skipPairs"`
	SkipPeople    map[string]bool     `json:"skipPeople"`
	SkipWords     map[string]bool     `json:"skipWords"`
	StillUse      habitKeys           `json:"stillUse,omitempty"` // 系統說已經不用、使用者說還會用的習慣
	Pins          []string            `json:"pins"`               // 使用者自己加進來的對話
	Skill         string              `json:"skill"`
	Fixes         []voice.Fix         `json:"fixes"`
	Answers       map[string][]string `json:"answers"`
	Guesses       map[string]Guess    `json:"guesses"`
	FriendGuesses map[string]Guess    `json:"friendGuesses,omitempty"` // 朋友作答的分數，跟自己分開記
	Versions      []Version           `json:"versions"`                // 由舊到新
	Now           int64               `json:"now"`                     // 現在用的是哪一版（Version.T）

	Caught   []tone.AIWord `json:"caught,omitempty"`   // 考試抓到的 AI 腔，見 Catch
	Cards    []voice.Card  `json:"cards,omitempty"`    // 第 3 層：從驗證往來挑出的錯誤示範卡（10 到 20 張）
	Contrast string        `json:"contrast,omitempty"` // 第 3 層：對比筆記（別人會這樣，你不會，不含朋友原話）
	Hypos    []string      `json:"hypos,omitempty"`    // 第 3 層：驗證過分數有變好的行為假設

	Batch int      `json:"batch,omitempty"` // 現在是第幾批題目，0 是第 1 批，見 quiz.go
	Asked []string `json:"asked,omitempty"` // 出過的題目，換一批時避開，也永遠不當範例

	Trials []Trial `json:"trials,omitempty"` // 代筆的盲測，只記選了哪一邊，不存文章

	Home   string  `json:"home,omitempty"`   // 帳號合併之前是誰的進度，空的就是 Target
	Joined []State `json:"joined,omitempty"` // 合併時帶過來的其他份，拆開時還回去

	Fresh bool `json:"-"` // 下次計算時重挑對話，不沿用之前的

	newBatch bool // 下次計算時換一批題目，範例照舊
	epoch    int  // 讀出來時檔案是第幾次搬動，見 Core.Stale
}

// habitKeys 是習慣鍵（tone.Habit.Key）的集合。讀檔時把舊的中文鍵換成代號，Joined 裡的每一份也一樣。
type habitKeys map[string]bool

func (m *habitKeys) UnmarshalJSON(b []byte) error {
	var old map[string]bool
	if err := json.Unmarshal(b, &old); err != nil || old == nil {
		*m = nil
		return err
	}
	out := habitKeys{}
	for k, v := range old {
		if n := lang.HabitKey(k); n == k {
			out[k] = v
		} else if _, ok := old[n]; !ok { // 新舊都有的話，以新的為準
			out[n] = v
		}
	}
	*m = out
	return nil
}

// Version 是做過的一版成品，記得當時用了什麼、量出來多像。
type Version struct {
	T             int64               `json:"t"`
	Why           string              `json:"why"`
	Model         string              `json:"model,omitempty"`
	Skill         string              `json:"skill"`
	Answers       map[string][]string `json:"answers,omitempty"`
	Guesses       map[string]Guess    `json:"guesses,omitempty"`
	FriendGuesses map[string]Guess    `json:"friendGuesses,omitempty"`
	Examples      []string            `json:"examples,omitempty"` // 用了哪些對話
	Until         int64               `json:"until,omitempty"`    // 用到哪一天為止的紀錄
	Usable        int                 `json:"usable,omitempty"`
	Off           float64             `json:"off"` // 跟本人差多少，越小越像；-1 是還沒量
	N             int                 `json:"n"`   // 自己猜了幾題、騙到幾題（舊資料算自己）
	Fooled        int                 `json:"fooled"`
	FriendN       int                 `json:"friendN,omitempty"` // 朋友猜了幾題、騙到幾題
	FriendFooled  int                 `json:"friendFooled,omitempty"`
	Of            string              `json:"of,omitempty"` // 合併帳號時從哪一份帶過來的
	// 上面的答案和分數是第幾批題目的；更早幾批的收在 Past
	Batch int     `json:"batch,omitempty"`
	Past  []Round `json:"past,omitempty"`
}

const keepVersions = 20

// Keep 扣掉使用者不想用的對話。
func (s *State) Keep(ps []tone.Pair) []tone.Pair {
	return slices.DeleteFunc(slices.Clone(ps), func(p tone.Pair) bool { return s.SkipPairs[p.ID] || s.SkipPeople[p.PartnerID] })
}

// Examples 和 Questions 是真的會送出的對話。
func (s *State) Examples() []tone.Pair {
	if s.Result == nil {
		return nil
	}
	return s.Keep(s.Result.Examples)
}

func (s *State) Questions() []tone.Pair {
	if s.Result == nil {
		return nil
	}
	return s.Keep(s.Result.Questions)
}

// Quiz 是已經有 AI 答案的題目。
func (s *State) Quiz() []tone.Pair {
	return slices.DeleteFunc(s.Questions(), func(p tone.Pair) bool { return len(s.Answers[p.ID]) == 0 })
}

// Tally 是目前這一版猜了幾題、被騙幾題。
func (s *State) Tally() (n, fooled int) {
	for _, p := range s.Quiz() {
		if g, ok := s.Guesses[p.ID]; ok {
			if n++; !g.Right {
				fooled++
			}
		}
	}
	return n, fooled
}

// Gaps 是同一批題目裡，AI 和本人的差距。
func (s *State) Gaps() []tone.Gap { return s.gapsOf(s.Answers) }

func (s *State) gapsOf(ans map[string][]string) []tone.Gap {
	var mine, ai [][]string
	for _, p := range s.Questions() {
		if a := ans[p.ID]; len(a) > 0 {
			// AI 寫的是代號，我的也換成代號再量，兩邊的代號都不算
			masked := make([]string, len(p.Reply))
			for i, m := range p.Reply {
				masked[i] = chat.ApplyMasks(m, s.Masks)
			}
			mine, ai = append(mine, masked), append(ai, a)
		}
	}
	gs := append(tone.Compare(mine, ai, s.WritingLang()), tone.CompareWords(mine, ai, s.wordLists())...)
	slices.SortStableFunc(gs, func(a, b tone.Gap) int { return cmp.Compare(b.Off(), a.Off()) })
	return gs
}

// wordLists 是量用字要的清單：我的口頭禪、回話開頭（已經不用的不算），和 AI 腔。
func (s *State) wordLists() tone.Words {
	var w tone.Words
	if s.Result == nil {
		return w
	}
	p, gone := s.Profile(), map[string]bool{}
	for _, x := range s.Habits().Gone {
		gone[x.Word] = x.Word != ""
	}
	add := func(to []string, ps []tone.Phrase) []string {
		for _, x := range ps {
			if !gone[x.Word] && tone.Allowed(x.Word, s.Masks) {
				to = append(to, x.Word)
			}
		}
		return to
	}
	w.Phrases, w.Openers = add(nil, p.Phrases), add(nil, p.Openers)
	for _, x := range s.AIWords() {
		w.Avoid = append(w.Avoid, x.Word)
	}
	return w
}

// AIWords 是全部的 AI 腔：考試抓到的排前面（AI 用得多的先），再來是固定候選裡我幾乎不用的。
func (s *State) AIWords() (out []tone.AIWord) {
	seen := map[string]bool{}
	add := func(w tone.AIWord) {
		if !seen[w.Word] && !s.SkipWords[w.Word] && tone.Allowed(w.Word, s.Masks) {
			seen[w.Word] = true
			out = append(out, w)
		}
	}
	for _, w := range s.Caught {
		add(w)
	}
	if s.Result != nil {
		for _, p := range s.Result.Profile.Avoid {
			add(tone.AIWord{Word: p.Word, Me: p.Me, Others: p.Others})
		}
	}
	return out
}

// TopAIWords 是寫進檔案和畫面上的那幾個。
func (s *State) TopAIWords() []tone.AIWord {
	ws := s.AIWords()
	return ws[:min(len(ws), tone.MaxAvoid)]
}

// AvoidWords 回傳目前列在「幾乎不用」裡的 AI 腔詞清單，給 Tidy 收尾用。
func (s *State) AvoidWords() []string {
	ws := s.TopAIWords()
	out := make([]string, 0, len(ws))
	for _, w := range ws {
		if w.Word != "" {
			out = append(out, w.Word)
		}
	}
	return out
}

// SaidByAI 是清單裡 AI 考試時真的用過、而且這次還在用或檔案已經寫了的。畫面上只列這些。
func (s *State) SaidByAI() (out []string) {
	section := AvoidSection(s.Skill)
	for _, w := range s.TopAIWords() {
		if slices.ContainsFunc(s.Caught, func(x tone.AIWord) bool { return x.Word == w.Word }) && (w.Hits > 0 || strings.Contains(section, w.Word)) {
			out = append(out, w.Word)
		}
	}
	return out
}

// Catch 記下這次考試抓到的。以前抓到、這次沒用的還是留著（下次重做要帶著），只是次數歸零。
func (s *State) Catch(found []tone.AIWord) {
	out := slices.Clone(found)
	for _, w := range s.Caught {
		if !slices.ContainsFunc(found, func(x tone.AIWord) bool { return x.Word == w.Word }) {
			w.Hits = 0
			out = append(out, w)
		}
	}
	slices.SortStableFunc(out, func(a, b tone.AIWord) int { return b.Hits - a.Hits })
	s.Caught = out[:min(len(out), 36)]
}

func (s *State) words(p tone.Profile) tone.Profile {
	p.Phrases = slices.DeleteFunc(slices.Clone(p.Phrases), func(x tone.Phrase) bool { return s.SkipWords[x.Word] })
	return p
}

// Profile 是扣掉使用者不想給的詞之後的統計。
func (s *State) Profile() tone.Profile { return s.words(s.Result.Profile) }

func (s *State) Brief() voice.Brief {
	b := voice.Brief{Lang: s.WritingLang(), Habits: s.Habits(), Profile: s.Profile(), Examples: s.Examples(), Fixes: s.Fixes, Masks: s.Masks, Rel: map[string]tone.Profile{}}
	for k, x := range s.Result.Rel {
		b.Rel[k] = s.words(x.Profile)
	}
	b.Profile.Avoid = nil // 換成考試抓到的加上固定候選
	for _, w := range s.TopAIWords() {
		b.Profile.Avoid = append(b.Profile.Avoid, tone.Phrase{Word: w.Word, Me: w.Me, Others: w.Others})
	}
	b.Writing = s.Writing()
	b.Contrast, b.Hypos, b.Cards = s.Contrast, s.Hypos, s.Cards
	return b
}

// WritingLang 是這份進度的人用哪一包語言規則（模仿別人時是那個人），還沒分析過是空的（當 zh-Hant）。
func (s *State) WritingLang() string {
	if s.Result == nil {
		return ""
	}
	return s.Result.Lang
}

// Writing 是寫文章用的材料，扣掉使用者不想用的對象和詞。學別人語氣時沒有代筆，不用送。
func (s *State) Writing() tone.Writing {
	if s.Result == nil || s.Target != "" {
		return tone.Writing{}
	}
	w := s.Result.Writing
	w.Tellings = slices.DeleteFunc(slices.Clone(w.Tellings), func(t tone.Telling) bool { return s.SkipPeople[t.PartnerID] || s.SkipPairs[t.ID] })
	w.Style.Links = slices.DeleteFunc(slices.Clone(w.Style.Links), func(x tone.Phrase) bool { return s.SkipWords[x.Word] })
	return w
}

// Habits 是要寫進檔案的新舊習慣：不要的詞、使用者取消勾選的拿掉。
func (s *State) Habits() tone.Habits {
	h := s.Result.Habits
	skip := func(x tone.Habit) bool { return s.SkipWords[x.Word] }
	return tone.Habits{New: slices.DeleteFunc(slices.Clone(h.New), skip),
		Gone: slices.DeleteFunc(slices.Clone(h.Gone), func(x tone.Habit) bool { return skip(x) || s.StillUse[x.Key] })}
}

func (s *State) Prompt() string { return voice.SkillPrompt(s.Brief()) }

// Suspects 是可能漏掉的名字。
func (s *State) Suspects() []string {
	var ts []string
	for _, p := range append(s.Examples(), s.Questions()...) {
		for _, t := range p.Context {
			ts = append(ts, t.Msgs...)
		}
		ts = append(ts, p.Reply...)
	}
	for _, t := range s.Writing().Tellings {
		ts = append(ts, t.Msgs...)
	}
	for i := range ts {
		ts[i] = chat.ApplyMasks(ts[i], s.Masks)
	}
	out := slices.DeleteFunc(chat.Suspects(ts), func(w string) bool { return s.SkipWords["ok:"+w] })
	return out[:min(len(out), 24)]
}

// ---------- 版本 ----------

// sync 把正在用的內容寫回它那一版的紀錄。
func (s *State) sync() {
	s.Versions = slices.Clone(s.Versions)
	for i := range s.Versions {
		if v := &s.Versions[i]; v.T == s.Now {
			v.Skill, v.Answers, v.Guesses, v.FriendGuesses = s.Skill, s.Answers, s.Guesses, s.FriendGuesses
			if v.BatchNo() != s.BatchNo() { // 這一版考的是別批，分數不要用現在的題目重算
				continue
			}
			v.N, v.Fooled = s.Tally()
			v.FriendN, v.FriendFooled = s.TallyBy(ByFriend)
			if v.Off = -1; len(s.Quiz()) > 0 {
				v.Off = tone.Distance(s.Gaps())
			}
		}
	}
}

// first 替有版本紀錄之前做的成品補一筆。
func (s *State) first() {
	if s.Now == 0 && s.Skill != "" {
		s.Now = 1
		s.Versions = append(slices.Clone(s.Versions), Version{T: 1, Why: "之前做的", Skill: s.Skill, Answers: s.Answers, Guesses: s.Guesses, FriendGuesses: s.FriendGuesses, Off: -1, Batch: s.Batch})
	}
}

// Adopt 開始用新的一版，舊的留在紀錄裡。
func (s *State) Adopt(skill, why, model string, answers map[string][]string) {
	s.first()
	s.sync()
	v := Version{T: max(time.Now().UnixMilli(), s.Now+1), Why: why, Model: model, Batch: s.Batch}
	s.ask(slices.Sorted(maps.Keys(answers)))
	for _, p := range s.Examples() {
		v.Examples = append(v.Examples, p.ID)
	}
	if s.Result != nil {
		v.Usable = s.Result.Usable
		for _, x := range s.Result.Sources {
			v.Until = max(v.Until, x.To)
		}
	}
	s.Skill, s.Answers, s.Guesses, s.FriendGuesses, s.Now = skill, answers, nil, nil, v.T
	s.Versions = append(s.Versions, v)
	over := -keepVersions
	for _, x := range s.Versions {
		if x.Of == "" {
			over++
		}
	}
	s.Versions = slices.DeleteFunc(s.Versions, func(x Version) bool { // 從另一個帳號帶過來的不算在內，也不刪
		if x.Of != "" || over <= 0 {
			return false
		}
		over--
		return true
	})
	s.sync()
}

// Restore 換回以前的某一版。現在這一版也還在紀錄裡。
func (s *State) Restore(t int64) error {
	i := slices.IndexFunc(s.Versions, func(v Version) bool { return v.T == t })
	if i < 0 {
		return errors.New("找不到這一版")
	}
	s.sync()
	s.Versions = slices.Clone(s.Versions)
	s.Versions[i].move(s.BatchNo()) // 換回來的那一版，在現在這批題目上還沒考過
	v := s.Versions[i]
	s.Skill, s.Answers, s.Guesses, s.FriendGuesses, s.Now = v.Skill, v.Answers, v.Guesses, v.FriendGuesses, v.T
	return nil
}

// ---------- 設定 ----------

type Settings struct {
	Me      map[string]string `json:"me"`      // 每個平台上哪個是你
	MeID    map[string]string `json:"meID"`    // 那個帳號的編號，平台有給才有。改名字也認得
	Current string            `json:"current"` // 正在做誰，空的是自己
	Writer  string            `json:"writer"`  // 寫檔案用的模型
	Chatter string            `json:"chatter"` // 聊天用的模型
	// 用哪個 AI，空的是 Antigravity。上面兩個是 Antigravity 的模型，Claude Code 的另外記。
	AI            string   `json:"ai,omitempty"`
	ClaudeWriter  string   `json:"claudeWriter,omitempty"`
	ClaudeChatter string   `json:"claudeChatter,omitempty"`
	ClaudePath    string   `json:"claudePath,omitempty"` // 手動選的 claude 位置
	File          string   `json:"file"`                 // 成品的 name
	NoCheck       bool     `json:"noCheck"`              // 做完不要自動檢查
	Recall        bool     `json:"recall"`               // 聊天時附上類似的過去回覆
	Critique      bool     `json:"critique,omitempty"`   // 聊天時請 AI 批改重寫，最多 2 輪
	Apart         []string `json:"apart"`                // 使用者說不是同一個人的
	Auto          []string `json:"auto"`                 // 加密前後同名，自動合併的
	Maybe         []string `json:"maybe,omitempty"`      // 從 dixi-chat 或 ChatLab 來的，可能跟本來就有的是同一個聊天
	Paired        bool     `json:"paired"`               // 現在的紀錄已經找過加密前後同名的
	Asked         int64    `json:"asked"`                // 上次檢查更新
	Years         int      `json:"years"`                // 以前選過只看最近幾年，0 或 AllYears 是照建議
	// 出生年和使用者自己改過的年份。只存在這台電腦，不會送給 AI。
	Birth      int                `json:"birth,omitempty"`
	YearLevels map[int]tone.Level `json:"yearLevels,omitempty"`
	Place      string             `json:"place,omitempty"` // 上次代筆選的平台
	Mute       chat.Mute          `json:"mute"`            // 哪些訊息不算講話

	// 做人格時分清楚對象，見 persona.go
	PartnerVoice bool            `json:"partnerVoice,omitempty"` // 把對另一半的口氣寫進檔案
	NotPartner   []string        `json:"notPartner,omitempty"`   // 問過「是不是另一半」、使用者說不是的人
	Typed        map[string]bool `json:"typed,omitempty"`        // 被當成貼上、但使用者說是自己打的
	SkipWeeks    map[string]bool `json:"skipWeeks,omitempty"`    // 做人格時不要用的週
}

// Mine 是每個平台上哪個是你。有編號就用編號，名字會改。
func (s Settings) Mine() map[string]string {
	me := maps.Clone(s.Me)
	for k, id := range s.MeID {
		if me[k] != "" {
			me[k] = chat.ByID(id)
		}
	}
	return me
}

// learn 記下選過的「你」是哪個帳號編號，回傳有沒有新的。以前選的時候還不知道編號。
func (s *Settings) learn(lib *chat.Library) (changed bool) {
	for src := range s.Me {
		id := lib.Folk.ID(src, lib.Me[src])
		if s.MeID[src] == "" && id != "" && lib.Me[src] == lib.Folk.Now(src, s.Me[src]) {
			s.MeID = maps.Clone(s.MeID)
			if s.MeID == nil {
				s.MeID = map[string]string{}
			}
			s.MeID[src], changed = id, true
		}
	}
	return changed
}

// self 記下檔案裡有寫的「你」（Discord 官方資料包），不用再問。使用者自己選過的不動；說過「先不用」的，現在知道了就用。
func (s *Settings) self(raw *chat.Library) {
	for src, id := range raw.Self {
		if me := s.Me[src]; me != "" && me != "-" {
			continue
		}
		s.Me, s.MeID = maps.Clone(s.Me), maps.Clone(s.MeID)
		if s.Me == nil {
			s.Me = map[string]string{}
		}
		if s.MeID == nil {
			s.MeID = map[string]string{}
		}
		s.Me[src], s.MeID[src] = raw.Folk.Name(src, id), id
	}
}

// when 把「每一年算多少」的設定交給分析。出生年是使用者自己的，模仿別人時不用。
func (s Settings) when(o *tone.Options, target string) {
	o.Years, o.Levels, o.Birth = s.Years, s.YearLevels, s.Birth
	if target != "" {
		o.Birth = 0
	}
}

// yearKey 認算過的能不能沿用。
func (s Settings) yearKey() string { return fmt.Sprint(s.Years, s.Birth, s.YearLevels) }

// Provider 是現在用的那一種 AI。
func (s Settings) Provider() ai.Provider { return ai.New(s.AI, s.ClaudePath) }

// WriterModel 和 ChatterModel 是現在這個 AI 寫檔案、聊天用的模型。
func (s Settings) WriterModel() string {
	w, _ := s.Provider().Defaults()
	if s.AI == ai.Claude {
		return or(s.ClaudeWriter, w)
	}
	return or(s.Writer, w)
}

func (s Settings) ChatterModel() string {
	_, c := s.Provider().Defaults()
	if s.AI == ai.Claude {
		return or(s.ClaudeChatter, c)
	}
	return or(s.Chatter, c)
}

// SetWriter 和 SetChatter 記到現在這個 AI 的那一格。
func (s *Settings) SetWriter(model string) {
	if s.AI == ai.Claude {
		s.ClaudeWriter = model
	} else {
		s.Writer = model
	}
}

func (s *Settings) SetChatter(model string) {
	if s.AI == ai.Claude {
		s.ClaudeChatter = model
	} else {
		s.Chatter = model
	}
}

func (s Settings) FileName() string { return or(s.File, "my-tone") }

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// FileName 把使用者打的名稱改成 SKILL.md 能用的：小寫英文、數字和連字號。
func FileName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else if b.Len() > 0 && !strings.HasSuffix(b.String(), "-") {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	return strings.Trim(out[:min(len(out), 64)], "-")
}

// writeJSON 先寫到旁邊再換過去，寫到一半斷電也不會壞。
func writeJSON(file string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return write(file, b)
}

func write(file string, b []byte) error {
	err := os.MkdirAll(filepath.Dir(file), 0o700)
	if err != nil {
		return err
	}
	if err = os.WriteFile(file+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(file+".tmp", file)
}

// ErrBroken 是存檔讀不出來，已經另外備份。
var ErrBroken = errors.New("上次的進度讀不出來，已經另外備份。請重新開始。")

func readJSON(file string, v any) error {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil // 第一次用
	}
	if json.Unmarshal(b, v) != nil {
		os.Rename(file, file+".壞掉的備份") // 留一份，不要默默蓋掉
		return ErrBroken
	}
	return nil
}
