package tone_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
	"dixi/internal/voice"
)

func personaLib(t *testing.T) *chat.Library {
	t.Helper()
	dir := t.TempDir()
	if err := tonetest.WritePersona(dir); err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Load([]string{filepath.Join(dir, "instagram-persona"), filepath.Join(dir, "facebook-persona")}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return lib
}

func tag(lib *chat.Library, name, rel string) {
	for _, c := range lib.Convs {
		if c.Name == name {
			c.Relation = rel
		}
	}
}

func rate(p tone.Profile, name string) float64 {
	for _, r := range p.Rates {
		if r.Name == name {
			return r.Me
		}
	}
	return 0
}

func TestPersona(t *testing.T) {
	lib := personaLib(t)
	lover := func(r *tone.Result) (p tone.Person) {
		for _, x := range r.Stats.People {
			if x.Name == tonetest.Lover {
				return x
			}
		}
		t.Fatal("找不到另一半")
		return
	}
	analyze := func(o tone.Options) *tone.Result {
		r, err := tone.Analyze(lib, o)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	prompt := func(r *tone.Result) string {
		b := voice.Brief{Profile: r.Profile, Examples: r.Examples, Rel: map[string]tone.Profile{}}
		for k, x := range r.Rel {
			b.Rel[k] = x.Profile
		}
		return voice.SkillPrompt(b)
	}
	before := analyze(tone.Options{})
	if lover(before).Maybe != 1 {
		t.Errorf("沒有提示可能是另一半：%d", lover(before).Maybe)
	}
	for _, p := range before.Stats.People {
		if p.Name != tonetest.Lover && p.Maybe != 0 {
			t.Errorf("%s 不該被提示", p.Name)
		}
	}
	if rate(before.Profile, "波浪號") < 10 {
		t.Fatalf("沒標之前應該算進另一半的波浪號：%+v", before.Profile.Rates)
	}

	tag(lib, tonetest.Lover, chat.Partner)
	tag(lib, tonetest.Elder, chat.Work)
	r := analyze(tone.Options{})
	if v := rate(r.Profile, "波浪號"); v > 1 {
		t.Errorf("另一半的口氣還在平常裡：波浪號 %v", v)
	}
	if v := rate(r.Profile, "逗號"); v > 40 {
		t.Errorf("長輩／工作的客氣話還在平常裡：逗號 %v", v)
	}
	if lover(r).Mine == 0 {
		t.Error("統計頁面應該還看得到另一半")
	}
	if lover(r).Maybe != 0 {
		t.Error("標過了還在問")
	}
	for _, p := range append(slices.Clone(r.Examples), r.Questions...) {
		if p.Partner == tonetest.Lover || p.Partner == tonetest.English {
			t.Errorf("不該拿 %s 當範例", p.Partner)
		}
		for _, m := range p.Reply {
			if slices.Contains(tonetest.Pasted, m) {
				t.Error("貼上的長文被挑成範例")
			}
		}
	}
	if r.Persona.Pasted != len(tonetest.Pasted) {
		t.Errorf("貼上的長文 %d 則", r.Persona.Pasted)
	}
	if r.Persona.Foreign != 1 || r.Persona.Partner != 1 {
		t.Errorf("外語 %d、另一半 %d", r.Persona.Foreign, r.Persona.Partner)
	}
	text := prompt(r)
	if strings.Contains(text, "另一半會這樣") || strings.Contains(text, "寶貝") || strings.Contains(text, "對另一半") {
		t.Error("開關沒開，不該寫另一半")
	}
	for _, want := range []string{"對長輩或工作上的人", "# 外語", "主要用英文聊", "# 依平台調整", "在 Messenger"} {
		if !strings.Contains(text, want) {
			t.Errorf("SkillPrompt 少了「%s」", want)
		}
	}
	if strings.Contains(text, "this weekend") || strings.Contains(text, "weekend") {
		t.Error("外語原文不該出現")
	}
	on := prompt(analyze(tone.Options{PartnerVoice: true}))
	if !strings.Contains(on, "對另一半會這樣") || strings.Contains(on, "寶貝") {
		t.Error("開關打開要有那一段，而且沒有原文")
	}

	// 爆量那一週
	i := slices.IndexFunc(r.Persona.Moods, func(m tone.Mood) bool { return m.Week == "2025-06-02" })
	if i < 0 {
		t.Fatalf("沒有列出爆量的那一週：%+v", r.Persona.Moods)
	}
	skipped := analyze(tone.Options{SkipWeeks: map[string]bool{"2025-06-02": true}})
	if rate(skipped.Profile, "驚嘆號") >= rate(r.Profile, "驚嘆號") {
		t.Errorf("排除那週後驚嘆號沒變少：%v → %v", rate(r.Profile, "驚嘆號"), rate(skipped.Profile, "驚嘆號"))
	}
	if !slices.ContainsFunc(skipped.Persona.Moods, func(m tone.Mood) bool { return m.Week == "2025-06-02" }) {
		t.Error("關掉的週要還看得到，才開得回來")
	}

	// 放回去
	k := tone.NewSkip(lib, tone.Options{})
	list := k.PastedList(lib, tone.Options{}, 0)
	if len(list) != len(tonetest.Pasted) {
		t.Fatalf("清單有 %d 則", len(list))
	}
	back := analyze(tone.Options{Typed: map[string]bool{list[0].Key: true}})
	if back.Persona.Pasted != len(tonetest.Pasted)-1 {
		t.Errorf("說是自己打的之後還有 %d 則", back.Persona.Pasted)
	}
}
