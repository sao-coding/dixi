package core

import (
	"strings"
	"testing"

	"dixi/internal/tone"
	"dixi/internal/voice"
)

func TestShowExamples(t *testing.T) {
	in := voice.Brief{Examples: make([]tone.Pair, 60)}
	old := "- 放 15 到 25 個範例，涵蓋不同情況。對方說的話改寫成一句情境描述，不要照抄；我的回覆照原文，一則一行，用「> 」開頭。\n"
	base := voice.SkillPrompt(in)
	if !strings.Contains(base, old) {
		t.Fatal("沒指定數量時，範例那一行變了")
	}
	for n, want := range map[int]string{40: "放大約 40 個範例（37 到 43）", 2: "放大約 2 個範例（1 到 5）", 99: "放大約 60 個範例（57 到 63）"} {
		in.Show = n
		line := strings.Replace(old, "放 15 到 25 個範例", want, 1)
		if got := voice.SkillPrompt(in); got != strings.Replace(base, old, line, 1) {
			t.Errorf("Show=%d：除了那一行以外不該有別的不同，或那一行不是「%s」", n, want)
		}
	}
}

func TestVerdict(t *testing.T) {
	for _, x := range []struct {
		a, b []float64
		want string
	}{
		{[]float64{3.5, 3.3, 3.4}, []float64{2.0, 2.2, 2.1}, "B 比較像（差距 2.1 對 3.4），每一輪都是 B 比較小"},
		{[]float64{2.0, 2.2, 2.1}, []float64{3.5, 3.3, 3.4}, "A 比較像（差距 2.1 對 3.4），每一輪都是 A 比較小"},
		{[]float64{3, 3, 3}, []float64{2.9, 2.8, 3}, "看不出差別（差距 3.0 對 2.9，兩份差不多）"},
		{[]float64{2, 4, 3}, []float64{2.5, 2.5, 2.5}, "看不出差別（差距 3.0 對 2.5，但同一份每輪就差到 2.0）"},
		{[]float64{3, 4, 4}, []float64{2, 3.2, 2}, "B 比較像（差距 2.4 對 3.7），每一輪都是 B 比較小"},
		{[]float64{3}, []float64{1}, "B 比較像（差距 1.0 對 3.0），只考了一輪，不知道起伏多大，建議多考幾輪"},
	} {
		if got := Verdict(x.a, x.b); got != x.want {
			t.Errorf("%v %v：%s，應該是 %s", x.a, x.b, got, x.want)
		}
	}
}
