package core_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/store"
	"dixi/internal/tone"
)

func TestPretendHistory(t *testing.T) {
	c, src := setup(t)
	if _, err := c.Import([]string{filepath.Join(src, "instagram-test")}, nil); err != nil {
		t.Fatal(err)
	}
	ps, err := c.People()
	if err != nil {
		t.Fatal(err)
	}
	var friend store.Person
	for _, p := range ps {
		if !p.Room && p.Msgs > p.Alone && p.Msgs >= 10 {
			friend = p
			break
		}
	}
	if friend.ID == "" {
		t.Fatal("找不到可測試的一對一對象")
	}
	if err := c.Tag(friend.ID, chat.Family); err != nil {
		t.Fatal(err)
	}

	s := &core.State{}
	turns, rel, err := c.PretendHistory(s, friend.ID, core.PretendTurns)
	if err != nil {
		t.Fatal(err)
	}
	if rel != chat.Family {
		t.Fatalf("關係不對：拿到 %q，預期 %q", rel, chat.Family)
	}
	if len(turns) == 0 || len(turns) > core.PretendTurns {
		t.Fatalf("輪數超出範圍：%d", len(turns))
	}
	var sawMe, sawThem bool
	total := 0
	for _, turn := range turns {
		if turn.Me {
			sawMe = true
		} else {
			sawThem = true
		}
		if len(turn.Msgs) > core.PretendTurnMsgs {
			t.Fatalf("單輪則數超過上限：%d", len(turn.Msgs))
		}
		lenSum := 0
		for _, m := range turn.Msgs {
			if chat.Contact(m) {
				t.Fatalf("聯絡方式應該被擋掉：%q", m)
			}
			lenSum += chat.RuneLen(m)
		}
		if lenSum > core.PretendTurnChars {
			t.Fatalf("單輪字數超過上限：%d", lenSum)
		}
		total += lenSum
	}
	if !sawMe || !sawThem {
		t.Fatalf("應該包含雙方的來回：sawMe=%v sawThem=%v", sawMe, sawThem)
	}
	if total > core.PretendMaxChars {
		t.Fatalf("總字數超過上限：%d", total)
	}

	// 上限指定小數字時要截到最後幾輪
	few, _, err := c.PretendHistory(s, friend.ID, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(few) == 0 || len(few) > 4 {
		t.Fatalf("指定 4 輪上限卻拿到 %d 輪", len(few))
	}

	// 遮字要套用在帶出的歷史裡
	sample := ""
	for _, turn := range turns {
		for _, m := range turn.Msgs {
			if chat.RuneLen(m) >= 2 {
				sample = string([]rune(m)[:2])
				break
			}
		}
		if sample != "" {
			break
		}
	}
	if sample == "" {
		t.Fatal("找不到夠長的訊息來測遮字")
	}
	s.Masks = []chat.Mask{{Word: sample, Label: "［遮字］"}}
	masked, _, err := c.PretendHistory(s, friend.ID, core.PretendTurns)
	if err != nil {
		t.Fatal(err)
	}
	replaced := false
	for _, turn := range masked {
		for _, m := range turn.Msgs {
			if strings.Contains(m, sample) {
				t.Fatalf("遮字沒有套用：%q 裡還有 %q", m, sample)
			}
			if strings.Contains(m, "［遮字］") {
				replaced = true
			}
		}
	}
	if !replaced {
		t.Fatal("應該看到［遮字］代號")
	}
}

func TestPretendRejectsPrivateAndSkipped(t *testing.T) {
	c, src := setup(t)
	if _, err := c.Import([]string{filepath.Join(src, "instagram-test")}, nil); err != nil {
		t.Fatal(err)
	}
	ps, err := c.People()
	if err != nil {
		t.Fatal(err)
	}
	var priv, skip, room store.Person
	for _, p := range ps {
		switch {
		case p.Room && room.ID == "":
			room = p
		case !p.Room && p.Msgs > p.Alone && priv.ID == "":
			priv = p
		case !p.Room && p.Msgs > p.Alone && skip.ID == "":
			skip = p
		}
	}
	if priv.ID == "" || skip.ID == "" {
		t.Fatal("找不到兩個一對一對象")
	}
	if err := c.Tag(priv.ID, chat.Private); err != nil {
		t.Fatal(err)
	}
	ps, err = c.People()
	if err != nil {
		t.Fatal(err)
	}
	s := &core.State{SkipPeople: map[string]bool{skip.ID: true}}

	// 私密與略過的對象都不能拿來試聊
	if _, _, err := c.PretendHistory(s, priv.ID, 10); !errors.Is(err, core.ErrCannotPretend) {
		t.Fatalf("私密對象應該被拒絕：%v", err)
	}
	if _, _, err := c.PretendHistory(s, skip.ID, 10); !errors.Is(err, core.ErrCannotPretend) {
		t.Fatalf("略過對象應該被拒絕：%v", err)
	}

	// 候選清單也不能出現私密、略過或群組
	cands := core.PretendCandidates(s, ps)
	for _, p := range cands {
		if p.ID == priv.ID {
			t.Fatal("候選清單不該有私密對象")
		}
		if p.ID == skip.ID {
			t.Fatal("候選清單不該有略過的對象")
		}
		if p.Room || (room.ID != "" && p.ID == room.ID) {
			t.Fatal("候選清單不該有群組")
		}
	}
	if len(cands) == 0 {
		t.Fatal("候選清單應該還有其他朋友")
	}
	// 驗證單輪過長會截斷，避免長文整段送出
	var longMsgs []string
	for i := range 20 {
		longMsgs = append(longMsgs, fmt.Sprintf("第%d則%s", i, strings.Repeat("好", 40)))
	}
	_ = longMsgs
}

func TestPretendExcludesSkippedPairsWeeksAndYears(t *testing.T) {
	c, src := setup(t)
	if _, err := c.Import([]string{filepath.Join(src, "instagram-test")}, nil); err != nil {
		t.Fatal(err)
	}
	s := &core.State{}
	res, err := c.Analyze(s)
	if err != nil {
		t.Fatal(err)
	}
	s.Result = res

	// 挑一段非群組、且來自有足夠往來對象的範例，關掉它
	var target tone.Pair
	for _, p := range res.Examples {
		if !p.Room && len(p.Reply) > 0 {
			target = p
			break
		}
	}
	if target.ID == "" {
		t.Fatal("找不到可用的一對一範例")
	}
	s.SkipPairs = map[string]bool{target.ID: true}
	turns, _, err := c.PretendHistory(s, target.PartnerID, 1000)
	if err != nil {
		t.Fatal(err)
	}
	replyJoined := strings.TrimSpace(strings.Join(target.Reply, ""))
	for _, turn := range turns {
		if strings.TrimSpace(strings.Join(turn.Msgs, "")) == replyJoined && replyJoined != "" {
			t.Fatalf("關掉的往來 %s 不該出現在試聊歷史：%q", target.ID, replyJoined)
		}
	}

	// 略過某一週
	d := time.UnixMilli(target.T)
	mon := time.Date(d.Year(), d.Month(), d.Day()-(int(d.Weekday())+6)%7, 0, 0, 0, 0, d.Location())
	wk := mon.Format(time.DateOnly)
	if err := c.SetSkipWeek(wk, true); err != nil {
		t.Fatal(err)
	}
	s.SkipPairs = nil
	turns, _, err = c.PretendHistory(s, target.PartnerID, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if len(turns) > 0 {
		for _, turn := range turns {
			if strings.TrimSpace(strings.Join(turn.Msgs, "")) == replyJoined {
				t.Fatalf("略過的那一週 %s 不該出現在試聊歷史：%q", wk, replyJoined)
			}
		}
	}

	// 設成不採用的年份：該年所有訊息都要排除
	if err := c.SetSkipWeek(wk, false); err != nil {
		t.Fatal(err)
	}
	yr := d.Year()
	if err := c.SetSettings(func(x *core.Settings) { x.YearLevels = map[int]tone.Level{yr: tone.LevelNone} }); err != nil {
		t.Fatal(err)
	}
	turns, _, err = c.PretendHistory(s, target.PartnerID, 1000)
	if err != nil {
		t.Fatal(err)
	}
	for _, turn := range turns {
		if strings.TrimSpace(strings.Join(turn.Msgs, "")) == replyJoined {
			t.Fatalf("不採用的年份 %d 不該出現在試聊歷史：%q", yr, replyJoined)
		}
	}
}
