package charts

import (
	"testing"
	"time"

	"dixi/gui/guitest"
	"dixi/gui/say"
	"dixi/internal/tone"
)

func TestPaceWords(t *testing.T) {
	guitest.OnlyZh(t)
	me := tone.Rhythm{Len: 6, Burst: 30, Wait: 60, Beat: tone.Beat{Short: 60, Ask: 10, End: 50, Punct: 0.2, Emoji: 0}}
	them := tone.Rhythm{Len: 12, Burst: 30, Wait: -1, Beat: tone.Beat{Short: 20, Ask: 11, End: 20, Punct: 0.5, Emoji: 0}}
	rows := PaceRows(me, them)
	for _, r := range rows {
		if r.ID == PacePunct || r.ID == "emoji" {
			t.Errorf("兩邊都幾乎沒有的不用畫：%s", r.ID)
		}
		if r.ID == PaceWait && r.Off != 0 {
			t.Error("一邊不知道多久回，不能說差很多")
		}
	}
	// 字數和短句是同一件事，只講字數
	if got := ClueText(PaceClues(rows), "對方", "一樣"); got != "跟對方比，你打得比較短，也比較常用語氣詞結尾" {
		t.Error(got)
	}
	if got := ClueText(PaceClues(PaceRows(me, me)), "大家", "一樣"); got != "一樣" {
		t.Error(got)
	}
	at := time.Date(2025, 3, 1, 23, 30, 0, 0, time.Local)
	p := &tone.Spree{From: at.UnixMilli(), To: at.Add(2*time.Hour + 6*time.Minute).UnixMilli()}
	if say.SpreeWhen(p) != "23:30 到 隔天 01:36" || say.SpreeLasted(p) != "2 小時 6 分" {
		t.Error(say.SpreeWhen(p), say.SpreeLasted(p))
	}
}
