// dixi-cli 是 Dixi 的指令版，跟桌面程式用同一份資料。
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"dixi/internal/ai"
	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/scratch"
	"dixi/internal/store"
	"dixi/internal/tone"
)

const usage = `dixi-cli：從聊天紀錄做出講話像你的 AI。跟 Dixi 桌面程式用同一份資料。

  import <匯出檔或資料夾>...      讀進聊天紀錄，重複的訊息只留一份
         --dry-run                只看裡面有什麼，不寫入
         --me <名稱或編號>        指定哪個帳號是你（也可寫 來源=名稱或編號）
  people                          列出聊天對象、群組，和 Discord 的頻道
  me [<來源>] [<名稱或編號>]      看或指定你在某個平台上是誰（會列出可選的名稱和編號）
  years [2021=少 …] [birth 年份|off] [before 年份] [reset]
                                  每一年算多少（核心、中、少、不採用）和出生年；不加東西是列出現在的
  mute [<一段字> [--whole]]       看或加不算講話的訊息，例如自動回覆。--whole 是整則一樣才算
  unmute <一段字或編號>           拿掉自己加的，或把自動認出來的放回去
  tag <人> <朋友|家人|另一半|長輩|私密|無>
  merge <人> <另一個帳號>         當成同一個人
  split <人>                      把合併過的拆開
  forget <人>                     從 Dixi 刪掉這個人的對話，匯出檔不動
  analyze [--me <名稱或編號>] [--json]
                                  算說話習慣
  search <一段字> [--mine | --theirs] [--in 對話] [--source 來源]
         [--from 2024-01-01] [--to 2024-12-31] [--old] [--limit 50] [--private] [--json]
                                  在所有聊天紀錄裡找訊息，新的在前面。--limit 0 是全部列出來
  examples [--search 字] [--pin 編號] [--unpin 編號] [--out 檔案.jsonl]
                                  看、找、加要給 AI 的對話
  skill --preview                 看要送給 AI 的全部內容，不會送出
  skill [--out 資料夾] [--no-check] [--yes]
                                  請 AI 寫出 SKILL.md
  skill --examples N --out 資料夾 [--yes]
                                  做一份放大約 N 個範例的，只存成檔案：不換掉你正在用的
                                  那一版，也不自動考試和修改。配 --preview 只看送出的內容
  ghost "要寫的東西" [--place 平台] [--file 文字檔] [--no-ask] [--no-check] [--yes]
                                  用做好的語氣代寫一份，印出成品。寫完會檢查 AI 味，只改抓到的句子。
                                  平台有 threads、ig、fb、blog、medium、readme、other。
                                  素材太少會先問你兩三題，--no-ask 或 --yes 就不問；--no-check 不檢查
  trial "要寫的東西" [--place 平台] [--file 文字檔] [--no-ask] [--yes]
                                  盲測：一般 AI 和 Dixi 各寫一篇，你選哪篇比較像你，再說哪篇是誰寫的
  eval [--skill 檔案] [--yes]     拿 AI 沒看過的對話考它，算出跟本人差多少
         --new-questions         換一批沒出過的題目。不同批的分數不能直接比
  ab <a.md> <b.md> [--rounds 3] [--yes] [--json]
                                  兩份檔案考同一批題目、輪流各考幾輪，比哪份比較像你。
                                  不會改到你存著的進度
  export --out <資料夾>           存出 SKILL.md、system-prompt.md
         --training               改存微調用的 train.jsonl、eval.jsonl
  export --format <dixi-chat|chatlab> [--out 檔案或資料夾] [--who 人] [--private] [--yes]
                                  把聊天紀錄存成別的軟體也讀得懂的檔案，沒有加密。
                                  dixi-chat 是完整的；chatlab 會先列出少掉什麼。
                                  標成私密、整個不算的不會放進去，除非加 --private
  validate <檔案>                 檢查 dixi-chat 或 ChatLab 檔案，只說哪裡不對，不印內容

人可以寫名字，同名時寫 people 列出來的編號。
analyze、examples、skill、eval、ab、export 可以加：
  --target <人> --i-have-consent  學這個人的語氣。對方要知道而且同意
每個指令都可以加：
  --data <資料夾>                 換一個放資料的地方
  --ai <agy|claude>               這次改用哪個 AI（agy 是 Antigravity，claude 是 Claude Code）。
                                  不加就照桌面程式「設定」裡選的
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "錯誤："+err.Error())
		os.Exit(1)
	}
}

type cli struct {
	*core.Core
	ctx      context.Context
	in       *bufio.Reader // 整個指令共用一個，才不會多讀掉後面的回答
	out, log io.Writer
	args     []string

	dry, json, preview, noCheck, yes, training, consent, whole bool
	target, search, pin, unpin, to, skill, meFlag              string
	show, rounds                                               string // skill --examples、ab --rounds

	file, place                      string // ghost、trial 附的文字檔，要發在哪裡
	noAsk                            bool   // 素材太少也不先問
	format, who                      string // export 存聊天紀錄用的
	mine, theirs, old, private       bool   // search 用的
	newQuestions                     bool   // eval 換一批題目
	where, source, from, till, limit string
}

var commands = map[string]struct {
	flags  string // 這個指令能用的旗標
	n      int    // 要有幾個參數，-1 是不限
	writes bool   // 會改到資料
	do     func(*cli) error
}{
	"import":   {"dry-run me", -1, true, (*cli).imports},
	"people":   {"", 0, false, (*cli).people},
	"me":       {"me", -1, false, (*cli).me},
	"years":    {"me", -1, true, (*cli).years},
	"mute":     {"whole", -1, true, (*cli).mute},
	"unmute":   {"", 1, true, (*cli).unmute},
	"tag":      {"", 2, true, (*cli).tag},
	"merge":    {"", 2, true, (*cli).merge},
	"split":    {"", 1, true, (*cli).split},
	"forget":   {"yes", 1, true, (*cli).forget},
	"analyze":  {"json target i-have-consent me", 0, true, (*cli).analyze},
	"search":   {"mine theirs in source from to old limit private json", 1, false, (*cli).searchAll},
	"examples": {"search pin unpin out target i-have-consent me", 0, true, (*cli).examples},
	"skill":    {"preview out no-check yes target i-have-consent examples me", 0, true, (*cli).write},
	"ghost":    {"file place no-ask no-check yes me", 1, false, (*cli).ghost},
	"trial":    {"file place no-ask yes me", 1, true, (*cli).trial},
	"eval":     {"skill yes target i-have-consent new-questions me", 0, false, (*cli).eval},
	"ab":       {"rounds yes json target i-have-consent me", 2, false, (*cli).ab},
	"export":   {"out training target i-have-consent format who private yes me", 0, false, (*cli).export},
	"validate": {"", 1, false, (*cli).validate},
}

func run(ctx context.Context, args []string, in io.Reader, out, log io.Writer) error {
	if len(args) == 0 || slices.Contains([]string{"help", "-h", "--help"}, args[0]) {
		fmt.Fprint(out, usage)
		return nil
	}
	cmd, ok := commands[args[0]]
	if !ok {
		return fmt.Errorf("沒有「%s」這個指令。執行 dixi-cli help 看有哪些", args[0])
	}
	c := &cli{ctx: ctx, in: bufio.NewReader(in), out: out, log: log}
	f := flag.NewFlagSet(args[0], flag.ContinueOnError)
	f.SetOutput(io.Discard)
	data := f.String("data", "", "")
	use := f.String("ai", "", "")
	for name, p := range map[string]*bool{"dry-run": &c.dry, "json": &c.json, "preview": &c.preview, "no-check": &c.noCheck, "no-ask": &c.noAsk, "yes": &c.yes, "training": &c.training, "i-have-consent": &c.consent, "whole": &c.whole, "mine": &c.mine, "theirs": &c.theirs, "old": &c.old, "private": &c.private, "new-questions": &c.newQuestions} {
		if slices.Contains(strings.Fields(cmd.flags), name) {
			f.BoolVar(p, name, false, "")
		}
	}
	for name, p := range map[string]*string{"me": &c.meFlag, "file": &c.file, "place": &c.place, "format": &c.format, "who": &c.who, "target": &c.target, "search": &c.search, "pin": &c.pin, "unpin": &c.unpin, "out": &c.to, "skill": &c.skill, "examples": &c.show, "rounds": &c.rounds, "in": &c.where, "source": &c.source, "from": &c.from, "to": &c.till, "limit": &c.limit} {
		if slices.Contains(strings.Fields(cmd.flags), name) {
			f.StringVar(p, name, "", "")
		}
	}
	for rest := args[1:]; ; { // 旗標放在參數前後都可以
		if err := f.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				fmt.Fprint(out, usage)
				return nil
			}
			return fmt.Errorf("看不懂這個寫法（%v）。執行 dixi-cli help 看用法", err)
		}
		if f.NArg() == 0 {
			break
		}
		c.args = append(c.args, f.Arg(0))
		rest = f.Args()[1:]
	}
	if cmd.n >= 0 && len(c.args) != cmd.n {
		return fmt.Errorf("%s 要 %d 個參數，你給了 %d 個。名字有空格時用引號包起來", args[0], cmd.n, len(c.args))
	}
	if *use != "" && !slices.Contains(ai.IDs, *use) {
		return fmt.Errorf("--ai 只能是 %s", strings.Join(ai.IDs, " 或 "))
	}
	dir := *data
	if dir == "" {
		var err error
		if dir, err = core.Home(); err == nil {
			err = core.Writable(dir)
		}
		if err != nil {
			return err
		}
	}
	scratch.Use(filepath.Join(dir, "tmp"))
	var err error
	if c.Core, err = core.Open(dir); err != nil {
		return err
	}
	defer c.Close()
	c.UseAI(*use)
	if (cmd.writes && !c.dry && !c.preview && c.show == "" || c.meFlag != "" && !c.dry) && c.Held() { // --examples 只存成檔案
		return core.ErrOpen
	}
	return cmd.do(c)
}

func (c *cli) say(f string, a ...any)  { fmt.Fprintf(c.out, f+"\n", a...) }
func (c *cli) note(f string, a ...any) { fmt.Fprintf(c.log, f+"\n", a...) }

// ask 要使用者打 y 才繼續。
func (c *cli) ask(q string) error {
	if c.yes {
		return nil
	}
	fmt.Fprintf(c.log, "%s [y/N] ", q)
	if s := strings.ToLower(c.line()); s != "y" && s != "yes" {
		return errors.New("沒有繼續。確定要做就回答 y，或加上 --yes")
	}
	return nil
}

// line 讀使用者打的一行，沒有東西可讀就是空的。
func (c *cli) line() string {
	l, _ := c.in.ReadString('\n')
	return strings.TrimSpace(l)
}

// find 用名字或編號找人。
func (c *cli) find(who string) (store.Person, error) {
	ps, err := c.People()
	if err != nil {
		return store.Person{}, err
	}
	var hit []store.Person
	for _, p := range ps {
		if p.ID == who {
			return p, nil
		}
		if strings.EqualFold(p.Name, who) {
			hit = append(hit, p)
		}
	}
	switch len(hit) {
	case 0:
		return store.Person{}, fmt.Errorf("找不到「%s」。執行 dixi-cli people 看有誰", who)
	case 1:
		return hit[0], nil
	}
	ids := []string{}
	for _, p := range hit {
		ids = append(ids, p.ID)
	}
	return store.Person{}, fmt.Errorf("有 %d 個「%s」，請改用編號：%s", len(hit), who, strings.Join(ids, "、"))
}

func (c *cli) formatErr(err error) error {
	if n := (*tone.NeedMe)(nil); errors.As(err, &n) {
		return errors.New(c.NeedMeMessage(n))
	}
	return err
}

// state 是要處理的那個人的進度，還沒算過就先算。
func (c *cli) state() (*core.State, error) {
	if c.Empty() {
		return nil, errors.New("還沒有聊天紀錄。先執行 dixi-cli import <匯出檔>")
	}
	reanalyze := false
	if c.meFlag != "" {
		picks, err := c.ApplyMe(c.meFlag)
		if err != nil {
			return nil, err
		}
		for _, p := range picks {
			c.note("已指定 %s上的你是「%s」", source(p.Source), p.Me)
		}
		reanalyze = true
	}
	id, name := "", ""
	if c.target != "" && c.target != "self" {
		if !c.consent {
			return nil, errors.New("學別人的語氣要先讓對方知道並同意。對方同意了，再加上 --i-have-consent")
		}
		p, err := c.find(c.target)
		if err != nil {
			return nil, err
		}
		id, name = p.ID, p.Name
	}
	s, _, err := c.Load(id)
	if err != nil {
		return nil, err
	}
	if id != "" && s.Name == "" {
		me, _, err := c.Load("")
		if err != nil {
			return nil, err
		}
		s.Name, s.Masks = name, me.Masks
	}
	if reanalyze {
		s.Repick()
	}
	if reanalyze || s.Result == nil || s.Result.Stats.Version != tone.StatsVersion {
		r, err := c.Analyze(s)
		if err != nil {
			return nil, c.formatErr(err)
		}
		s.Take(r)
	}
	return s, nil
}

func (c *cli) keep(s *core.State) error {
	err := c.Save(s)
	if s.Result != nil && len(s.Result.Dots) > 0 { // 從存檔讀出來、沒有重算的不帶圓點
		err = errors.Join(err, c.SaveDots(s.Target, s.Result.Dots))
	}
	return err
}

// again 在聊天紀錄變了之後重算你自己的。fresh 是連範例都重挑。
func (c *cli) again(fresh bool, change func(*core.State)) error {
	s, _, err := c.Load("")
	if err != nil {
		return err
	}
	if change != nil {
		change(s)
	}
	if fresh {
		s.Repick()
	}
	r, err := c.Analyze(s)
	if err != nil {
		if change != nil {
			_ = c.Save(s)
		}
		return c.formatErr(err)
	}
	s.Take(r)
	s.Me = s.Result.Me
	return c.keep(s)
}

// ---------- 指令 ----------

func source(s string) string {
	if n := chat.SourceName(s); n != s {
		return n + "（" + s + "）"
	}
	return s
}

func day(ms int64) string { return time.UnixMilli(ms).Format("2006-01-02") }

func (c *cli) imports() error {
	if len(c.args) == 0 {
		return errors.New("要給匯出檔的位置，例如 dixi-cli import ~/Downloads/instagram.zip")
	}
	for i, p := range c.args {
		abs, err := filepath.Abs(p)
		if err != nil {
			return err
		}
		c.args[i] = abs
	}
	if c.dry {
		return c.inspect()
	}
	r, err := c.Import(c.args, nil)
	if err != nil {
		return err
	}
	c.say("加了 %d 個對話、%d 則訊息，%d 則本來就有", r.Convs, r.Added, r.Repeated)
	if r.Bad > 0 {
		c.note("檔案裡有 %d 個地方壞掉，讀不出來，其他的都讀了。用 dixi-cli validate 看是哪裡", r.Bad)
	}
	addPaths := func(s *core.State) {
		for _, p := range c.args {
			if !slices.Contains(s.Paths, p) {
				s.Paths = append(s.Paths, p)
			}
		}
	}
	if c.meFlag != "" {
		picks, err := c.ApplyMe(c.meFlag)
		if err != nil {
			if s, _, loadErr := c.Load(""); loadErr == nil {
				addPaths(s)
				_ = c.Save(s)
			}
			return err
		}
		for _, p := range picks {
			c.say("已指定 %s上的你是「%s」", source(p.Source), p.Me)
		}
	}
	if err := c.again(r.Added > 0 || c.meFlag != "", addPaths); err != nil {
		return err
	}
	if srcs, err := c.MeSources(); err == nil {
		for _, ms := range srcs {
			if ms.Me == "" && len(ms.Candidates) > 0 {
				c.note("注意：%s 還沒指定哪個是你，所以沒有算進來。執行 dixi-cli me %s \"名字或編號\" 指定", source(ms.Source), ms.Source)
			}
		}
	}
	return nil
}

// inspect 只看裡面有什麼。
func (c *cli) inspect() error {
	lib, err := chat.Load(c.args, c.Settings().Mine(), nil)
	if err != nil {
		return err
	}
	if c.meFlag != "" {
		me, picks, err := c.ResolveMeInLibrary(lib, c.meFlag)
		if err != nil {
			return err
		}
		lib.Settle(me)
		for _, p := range picks {
			c.say("預覽指定 %s上的你是「%s」（不會寫入設定）", source(p.Source), p.Me)
		}
	}
	type sum struct {
		convs, groups, msgs int
		from, to            int64
	}
	all := map[string]*sum{}
	var order []string
	for _, v := range lib.Convs {
		x := all[v.Source]
		if x == nil {
			x = &sum{}
			all[v.Source] = x
			order = append(order, v.Source)
		}
		x.convs++
		if v.Group {
			x.groups++
		}
		x.msgs += len(v.Msgs)
		for _, m := range v.Msgs {
			if x.from == 0 || m.T < x.from {
				x.from = m.T
			}
			x.to = max(x.to, m.T)
		}
	}
	slices.Sort(order)
	for _, k := range order {
		x := all[k]
		who := "你是「" + lib.Me[k] + "」"
		if lib.Me[k] == "" {
			who = "還不知道哪個是你，匯入時加 --me \"名字或編號\"，或匯入後用 dixi-cli me 指定"
		}
		c.say("%s：%d 個對話（%d 個群組）、%d 則訊息，%s 到 %s，%s", source(k), x.convs, x.groups, x.msgs, day(x.from), day(x.to), who)
		if lib.Me[k] == "" && len(lib.Candidates[k]) > 0 {
			cs := lib.Candidates[k]
			more := ""
			if len(cs) > 10 {
				more = fmt.Sprintf("…等共 %d 個", len(cs))
				cs = cs[:10]
			}
			c.say("  可以選：%s%s", strings.Join(cs, "、"), more)
		}
		if k != chat.SealedSource && chat.InfoOf(k).App == "messenger" && all[chat.SealedSource] == nil && time.Since(time.UnixMilli(x.to)) > 90*24*time.Hour {
			c.say("  之後的聊天多半有加密，不在這份匯出裡，要另外從 Messenger 下載")
		}
	}
	fs, err := chat.Unknown(c.args)
	if err != nil {
		return err
	}
	if len(fs) == 0 {
		c.say("沒有沒見過的欄位")
	}
	for _, f := range fs {
		c.say("沒見過的欄位：%s（%d 則）", f.Name, f.N)
	}
	c.say("沒有寫入任何東西。要匯入就拿掉 --dry-run")
	return nil
}

func (c *cli) people() error {
	ps, err := c.People()
	if err != nil {
		return err
	}
	for _, p := range ps {
		rel := chat.RelationName(p.Relation)
		if rel == "" {
			rel = "-"
		}
		var src []string
		for _, a := range p.Accounts {
			if !slices.Contains(src, a.Source) {
				src = append(src, a.Source)
			}
		}
		l := fmt.Sprintf("%s\t%s\t%s\t%d 則\t%s", p.ID, p.Name, rel, p.Msgs, strings.Join(src, "、"))
		if p.Room {
			l += fmt.Sprintf("\t群組，%d 人", p.Members)
		}
		c.say("%s", l)
		for _, h := range p.Channels {
			name, off := "#"+h.Name, ""
			if h.Name == "" {
				name = "還沒記名稱的頻道，重新匯入就會補上"
			}
			if h.Off {
				off = "\t關掉了，不算"
			}
			c.say("\t%s\t%s\t%d 則%s", name, h.Folder, h.Msgs, off)
		}
	}
	t, err := c.Twins()
	if err != nil {
		return err
	}
	for _, x := range t.Pairs {
		c.note("可能是同一個人：%s（%s）和 %s（%s）。%s", x.A.ID, x.A.Name, x.B.ID, x.B.Name, strings.Join(x.Why, "；"))
	}
	if len(t.Pairs) > 0 {
		c.note("確定是同一個人再合併：dixi-cli merge 留下的人 併進來的人")
	}
	return nil
}

func (c *cli) printMeSources(srcs []core.MeSource, only string) {
	s, _, _ := c.Load("")
	var res *tone.Result
	if s != nil && s.Result != nil && s.Result.Stats.Version == tone.StatsVersion {
		res = s.Result
	}
	for _, ms := range srcs {
		if only != "" && ms.Source != only {
			continue
		}
		if ms.Me != "" {
			if res != nil && res.Me[ms.Source] == ms.Me {
				used := 0
				for _, x := range res.Sources {
					if x.Name == ms.Source {
						used = x.Used
						break
					}
				}
				c.say("%s：%s，分析用了你說的 %d 則", source(ms.Source), ms.Me, used)
			} else if ms.MeID != "" && ms.MeID != ms.Me {
				c.say("%s：%s（ID: %s，%d 個對話，執行 dixi-cli analyze 開始分析）", source(ms.Source), ms.Me, ms.MeID, ms.Convs)
			} else {
				c.say("%s：%s（%d 個對話，執行 dixi-cli analyze 開始分析）", source(ms.Source), ms.Me, ms.Convs)
			}
			continue
		}
		c.say("%s：還沒指定，所以沒有算進來。執行 dixi-cli me %s \"名字或編號\" 指定", source(ms.Source), ms.Source)
		for _, cand := range ms.Candidates {
			if cand.ID != "" && cand.ID != cand.Name {
				c.say("  %s\tID: %s", cand.Name, cand.ID)
			} else {
				c.say("  %s", cand.Name)
			}
		}
	}
}

func (c *cli) me() error {
	if c.meFlag != "" {
		if len(c.args) > 0 {
			return errors.New("不要同時寫參數和 --me")
		}
		if c.Held() {
			return core.ErrOpen
		}
		picks, err := c.ApplyMe(c.meFlag)
		if err != nil {
			return err
		}
		for _, p := range picks {
			c.say("已指定 %s上的你是「%s」", source(p.Source), p.Me)
		}
		return c.again(true, nil)
	}
	switch len(c.args) {
	case 0:
		srcs, err := c.MeSources()
		if err != nil {
			return err
		}
		c.printMeSources(srcs, "")
		return nil
	case 1:
		srcs, err := c.MeSources()
		if err != nil {
			return err
		}
		for _, ms := range srcs {
			if strings.EqualFold(ms.Source, c.args[0]) || strings.EqualFold(ms.Name, c.args[0]) {
				c.printMeSources(srcs, ms.Source)
				return nil
			}
		}
		if c.Held() {
			return core.ErrOpen
		}
		p, err := c.PickMe("", c.args[0])
		if err != nil {
			return err
		}
		c.say("已指定 %s上的你是「%s」", source(p.Source), p.Me)
		return c.again(true, nil)
	case 2:
		if c.Held() {
			return core.ErrOpen
		}
		p, err := c.PickMe(c.args[0], c.args[1])
		if err != nil {
			return err
		}
		c.say("已指定 %s上的你是「%s」", source(p.Source), p.Me)
		return c.again(true, nil)
	default:
		return errors.New("寫法是 dixi-cli me [<來源>] <名字或編號>，例如 dixi-cli me discord 王小明")
	}
}

// years 看或改每一年算多少。出生年只存在本機，不會送給 AI。
func (c *cli) years() error {
	set := c.Settings()
	s, err := c.state()
	if err != nil {
		return err
	}
	if len(c.args) == 0 {
		fmt.Fprintln(c.out, "年份\t檔位\t佔比\t輪數\t常用")
		for _, y := range s.Result.Years {
			fmt.Fprintf(c.out, "%d\t%s\t%.0f%%\t%d\t%s\n", y.Year, y.Level, y.Share*100, y.Turns, strings.Join(y.Top, " ")+" "+y.Trait)
		}
		if s.Result.Note != "" {
			fmt.Fprintln(c.out, s.Result.Note)
		}
		return nil
	}
	levels, birth, old := maps.Clone(set.YearLevels), set.Birth, set.Years
	if levels == nil {
		levels = map[int]tone.Level{}
	}
	bad := errors.New("看不懂。例如：years 2021=少 2019=不用、years birth 1995、years birth off、years before 2020、years reset")
	for i := 0; i < len(c.args); i++ {
		switch a := c.args[i]; a {
		case "reset":
			levels, old = map[int]tone.Level{}, 0
		case "birth", "before":
			if i++; i == len(c.args) {
				return bad
			}
			n, err := strconv.Atoi(c.args[i])
			switch {
			case a == "birth" && c.args[i] == "off":
				birth = 0
			case err != nil || n < 1920 || n > time.Now().Year():
				return bad
			case a == "birth":
				birth = n
			default: // 這年以前全部不用
				for _, y := range s.Result.Years {
					if y.Year < n {
						levels[y.Year] = tone.LevelNone
					}
				}
			}
		default:
			year, name, ok := strings.Cut(a, "=")
			n, err := strconv.Atoi(year)
			l, known := tone.ParseLevel(name)
			if !ok || err != nil || !known {
				return bad
			}
			levels[n] = l
		}
	}
	if err := c.SetSettings(func(s *core.Settings) { s.YearLevels, s.Birth, s.Years = levels, birth, old }); err != nil {
		return err
	}
	return c.again(true, nil)
}

func (c *cli) mute() error {
	if len(c.args) > 1 {
		return errors.New("一次加一段字，中間有空格時用引號包起來")
	}
	if len(c.args) == 0 {
		now, maybe, err := c.Muted()
		if err != nil {
			return err
		}
		row := func(id, why string, x chat.Muted) {
			fmt.Fprintf(c.out, "%s\t%s\t%d 則\t%s\n", id, why, x.N, strings.Join(strings.Fields(x.Text), " "))
		}
		for _, x := range now {
			switch {
			case x.Rule != nil && x.Rule.Whole:
				row("-", "你加的，整則一樣", x)
			case x.Rule != nil:
				row("-", "你加的", x)
			case x.Kept:
				row(x.ID, x.Why+"，現在有算", x)
			default:
				row(x.ID, x.Why, x)
			}
		}
		for _, x := range maybe {
			row("?", "可能是自動回覆，目前有算", x)
		}
		return nil
	}
	r := chat.Rule{Text: strings.TrimSpace(c.args[0]), Whole: c.whole}
	if r.Text == "" {
		return errors.New("要給一段字")
	}
	now, _, err := c.Muted()
	if err != nil {
		return err
	}
	if i := slices.IndexFunc(now, func(x chat.Muted) bool { return x.ID == r.Text && x.Kept }); i >= 0 { // 剛剛放回去的，又不要了
		if err := c.SetMute(func(m *chat.Mute) {
			m.Keep = slices.DeleteFunc(m.Keep, func(k string) bool { return k == r.Text })
		}); err != nil {
			return err
		}
		return c.again(false, nil)
	}
	m, err := c.TryMute(r)
	if err != nil {
		return err
	}
	if m.N == 0 {
		return errors.New("沒有這樣的訊息，或是已經不算了")
	}
	if err := c.SetMute(func(m *chat.Mute) { m.Rules = append([]chat.Rule{r}, m.Rules...) }); err != nil {
		return err
	}
	fmt.Fprintf(c.out, "去掉 %d 則，其中你說的 %d 則\n", m.N, m.Mine)
	return c.again(false, nil)
}

func (c *cli) unmute() error {
	now, _, err := c.Muted()
	if err != nil {
		return err
	}
	what := c.args[0]
	i := slices.IndexFunc(now, func(x chat.Muted) bool {
		return x.Rule != nil && x.Rule.Text == what || x.Rule == nil && x.ID == what && !x.Kept
	})
	if i < 0 {
		return fmt.Errorf("沒有「%s」。執行 mute 看有哪些", what)
	}
	if err := c.SetMute(func(m *chat.Mute) {
		if now[i].Rule != nil {
			m.Rules = slices.DeleteFunc(m.Rules, func(r chat.Rule) bool { return r.Text == what })
		} else {
			m.Keep = append(m.Keep, what)
		}
	}); err != nil {
		return err
	}
	return c.again(false, nil)
}

func (c *cli) tag() error {
	p, err := c.find(c.args[0])
	if err != nil {
		return err
	}
	rel, ok := "", c.args[1] == "無" || c.args[1] == "none"
	for _, r := range append(slices.Clone(chat.Relations), chat.Private) {
		if c.args[1] == r || c.args[1] == chat.RelationName(r) || r == chat.Work && (c.args[1] == "長輩" || c.args[1] == "工作" || c.args[1] == "同事") {
			rel, ok = r, true
		}
	}
	if !ok {
		return errors.New("關係只能是朋友、家人、另一半（前任也是）、長輩（工作上的人）、私密、無")
	}
	if err := c.Tag(p.ID, rel); err != nil {
		return err
	}
	return c.again(false, func(s *core.State) {
		if rel == chat.Private {
			s.Without(p.ID)
		}
	})
}

func (c *cli) merge() error {
	a, err := c.find(c.args[0])
	if err != nil {
		return err
	}
	b, err := c.find(c.args[1])
	if err != nil {
		return err
	}
	if a.ID == b.ID {
		return errors.New("這兩個已經是同一個人了")
	}
	if _, err := c.Merge(a.ID, b.ID); err != nil {
		return err
	}
	return c.again(false, nil)
}

func (c *cli) split() error {
	p, err := c.find(c.args[0])
	if err != nil {
		return err
	}
	if err := c.Split(p.ID); err != nil {
		return err
	}
	return c.again(false, nil)
}

func (c *cli) forget() error {
	p, err := c.find(c.args[0])
	if err != nil {
		return err
	}
	if err := c.ask(fmt.Sprintf("從 Dixi 刪掉跟 %s 的 %d 則訊息？你的匯出檔不會動", p.Name, p.Msgs)); err != nil {
		return err
	}
	n, err := c.Forget(p.ID)
	if err != nil {
		return err
	}
	c.say("刪掉了 %d 則訊息", n)
	if c.Empty() {
		return nil
	}
	return c.again(false, func(s *core.State) { s.Without(p.ID) })
}

func (c *cli) analyze() error {
	s, err := c.state()
	if err != nil {
		return err
	}
	r, err := c.Analyze(s)
	if err != nil {
		return err
	}
	s.Take(r)
	if err := c.keep(s); err != nil {
		return err
	}
	if c.json {
		e := json.NewEncoder(c.out)
		e.SetIndent("", "  ")
		return e.Encode(struct {
			Profile tone.Profile `json:"profile"`
			Stats   tone.Stats   `json:"stats"`
		}{s.Result.Profile, s.Result.Stats})
	}
	c.say("能用的對話 %d 段，挑了 %d 段當範例、%d 段當考題", s.Result.Usable, len(s.Examples()), len(s.Questions()))
	for _, f := range s.Profile().Facts() {
		l := f.Title + "。" + f.Detail
		if s.Name != "" {
			l = strings.ReplaceAll(l, "你", s.Name)
		}
		c.say("%s", l)
	}
	if w := s.Writing(); w.Style.Msgs > 0 {
		c.say("寫文章的基準：%s", w.Style.Summary())
		c.say("你自己講一件事的段落找到 %d 段，挑了 %d 段", w.Found, len(w.Tellings))
	}
	return nil
}

func (c *cli) examples() error {
	s, err := c.state()
	if err != nil {
		return err
	}
	if c.pin != "" || c.unpin != "" {
		s.Pins = slices.DeleteFunc(slices.Clone(s.Pins), func(id string) bool { return id == c.unpin || id == c.pin })
		if c.pin != "" {
			s.Pins = append(s.Pins, c.pin)
		}
		r, err := c.Analyze(s)
		if err != nil {
			return err
		}
		s.Take(r)
		if c.pin != "" && !slices.ContainsFunc(s.Examples(), func(p tone.Pair) bool { return p.ID == c.pin }) {
			return errors.New("找不到這段對話。用 examples --search 找編號")
		}
		if err := c.keep(s); err != nil {
			return err
		}
	}
	ps := s.Examples()
	if c.search != "" {
		if ps, err = c.Search(s, c.search, 20); err != nil {
			return err
		}
	}
	out := c.out
	if c.to != "" {
		f, err := os.Create(c.to)
		if err != nil {
			return err
		}
		defer f.Close()
		out = f
	}
	e := json.NewEncoder(out)
	e.SetEscapeHTML(false)
	for _, p := range ps {
		p.Full = nil // 只列 AI 會看到的部分
		if err := e.Encode(p); err != nil {
			return err
		}
	}
	c.note("%d 段對話", len(ps))
	return nil
}

func (c *cli) write() error {
	s, err := c.state()
	if err != nil {
		return err
	}
	show := 0
	if c.show != "" {
		if show, err = strconv.Atoi(c.show); err != nil || show < 1 {
			return errors.New("--examples 要是 1 以上的數字")
		}
		if n := len(s.Examples()); show > n {
			c.note("只會給 AI %d 段對話，範例數改成 %d", n, n)
			show = n
		}
	}
	if c.preview {
		c.say("%s", s.PromptShowing(show))
		return nil
	}
	if len(s.Examples()) < core.MinExamples {
		return errors.New("留下的對話太少，至少要 10 段才學得出來")
	}
	if show > 0 && c.to == "" {
		return errors.New("--examples 做出來的只存成檔案，要用 --out 指定存到哪個資料夾")
	}
	if err := c.send(s, len(s.Examples())); err != nil {
		return err
	}
	if show > 0 {
		if err := os.MkdirAll(c.to, 0o755); err != nil { // 存不了就不要送
			return err
		}
	}
	c.note("AI 正在讀對話，大約要一兩分鐘")
	skill, err := c.WriteShowing(c.ctx, s, show, nil)
	if err != nil {
		return err
	}
	if show > 0 { // 只存成檔案，不呼叫 keep，存著的進度不動
		s.Skill = skill
		if err := core.ExportSkill(s, c.to); err != nil {
			return err
		}
		c.say("存好了：%s。你正在用的那一版沒有換掉", filepath.Join(c.to, "SKILL.md"))
		return nil
	}
	model := c.Settings().WriterModel()
	s.Adopt(skill, map[bool]string{true: "第一次做", false: "重新做"}[s.Skill == ""], model, nil)
	if err := c.keep(s); err != nil {
		return err
	}
	if !c.noCheck {
		if err := c.check(s, model); err != nil {
			c.note("自動檢查沒做完：%s。寫好的那一版已經留著", strings.TrimRight(err.Error(), "。"))
		}
	}
	if c.to == "" {
		c.say("%s", s.Skill)
		return nil
	}
	return c.export()
}

// check 拿沒看過的對話考它，不像就改，真的比較像才換上。
func (c *cli) check(s *core.State, model string) error {
	c.note("拿它沒看過的對話考它")
	ans, err := c.Answer(c.ctx, s, s.Skill)
	if err != nil {
		return err
	}
	s.Answered(ans)
	if err := c.catch(s, ans); err != nil {
		return err
	}
	if err := c.keep(s); err != nil {
		return err
	}
	for range core.MaxRounds {
		skill, got, ok, err := c.Better(c.ctx, s, s.Skill, s.Answers)
		if err != nil || !ok {
			return err
		}
		if err := c.catch(s, got); err != nil {
			return err
		}
		s.Adopt(skill, "自動改得更像", model, got)
		c.note("改了一版，更像了")
		if err := c.keep(s); err != nil {
			return err
		}
	}
	return nil
}

// catch 抓這次考卷裡的 AI 腔。
func (c *cli) catch(s *core.State, ans map[string][]string) error {
	words, err := c.Caught(s, ans)
	s.Catch(words)
	return err
}

// send 在送出聊天內容之前問一次。
func (c *cli) send(s *core.State, n int) error {
	if c.yes {
		return nil
	}
	p := c.Settings().Provider()
	long := ""
	if k := len(s.Writing().Tellings); k > 0 && c.skill == "" && n == len(s.Examples()) { // 考試只送題目
		long = fmt.Sprintf("、%d 段你自己講一件事的話", k)
	}
	c.note("會把 %d 段對話%s經過 %s 送給 %s 的模型。電話、網址這類聯絡方式已經避開。", n, long, p.Name(), p.Maker())
	if w := s.Suspects(); len(w) > 0 {
		c.note("這些可能是漏掉的名字，要遮的話到桌面程式裡遮：%s", strings.Join(w, "、"))
	}
	c.note("想先看送出的內容，用 dixi-cli skill --preview")
	return c.ask("送出？")
}

func (c *cli) eval() error {
	s, err := c.state()
	if err != nil {
		return err
	}
	skill := s.Skill
	if c.skill != "" {
		b, err := os.ReadFile(c.skill)
		if err != nil {
			return err
		}
		skill = string(b)
	}
	if skill == "" {
		return errors.New("還沒有成品可以考。先執行 dixi-cli skill，或用 --skill 指定檔案")
	}
	var next *tone.Result
	if c.newQuestions {
		if c.Held() {
			return core.ErrOpen
		}
		if next, err = c.NewQuestions(s); err != nil {
			return err
		}
		s.NewBatch(next)
	}
	if err := c.send(s, len(s.Questions())); err != nil {
		return err
	}
	ans, err := c.Answer(c.ctx, s, skill)
	if err != nil {
		return err
	}
	s.Answered(ans)
	if err := c.catch(s, ans); err != nil {
		return err
	}
	if c.newQuestions { // 換題要記下來，下次才不會又出到
		if err := c.keep(s); err != nil {
			return err
		}
	}
	gs := s.Gaps()
	c.say("第 %d 批題目，考了 %d 題。項目：本人／AI", s.BatchNo(), len(s.Quiz()))
	for _, g := range gs {
		unit := ""
		if g.Percent {
			unit = "%"
		}
		c.say("%s：%.1f%s／%.1f%s", g.Name, g.Me, unit, g.AI, unit)
	}
	c.say("總差距 %.2f，越小越像", tone.Distance(gs))
	if ws := s.SaidByAI(); len(ws) > 0 {
		c.say("AI 會講、你幾乎不講：%s", strings.Join(ws, "、"))
	}
	return nil
}

func (c *cli) export() error {
	if c.format != "" {
		return c.share()
	}
	if c.who != "" || c.private {
		return errors.New("--who 和 --private 要跟 --format 一起用")
	}
	s, err := c.state()
	if err != nil {
		return err
	}
	if c.to == "" {
		return errors.New("要用 --out 指定存到哪個資料夾")
	}
	if err := os.MkdirAll(c.to, 0o755); err != nil {
		return err
	}
	if c.training {
		train, eval, err := c.ExportTraining(s, c.to)
		if err == nil {
			c.say("存好了，train.jsonl 有 %d 組，eval.jsonl 有 %d 組", train, eval)
		}
		return err
	}
	if err := core.ExportSkill(s, c.to); err != nil {
		return err
	}
	c.say("存好了：%s", filepath.Join(c.to, "SKILL.md"))
	return nil
}
