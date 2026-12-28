package agy_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dixi/internal/agy"
	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
	"dixi/internal/voice"
)

// 這兩個測試用虛構資料真的跟 AI 說話，彼此獨立，可以同時跑：
// TONE_LIVE=1 go test ./internal/agy -run 'TestLive' -v

func result(t *testing.T) *tone.Result {
	if os.Getenv("TONE_LIVE") == "" {
		t.Skip("沒有設定 TONE_LIVE")
	}
	t.Parallel()
	d := t.TempDir()
	if err := tonetest.WriteFixture(d); err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Load([]string{filepath.Join(d, "instagram-test")}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := tone.Analyze(lib, tone.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestLiveWrite(t *testing.T) {
	r := result(t)
	t0 := time.Now()
	out, err := once(context.Background(), agy.Writer, voice.SkillPrompt(voice.Brief{Profile: r.Profile, Examples: r.Examples}), nil)
	if err != nil {
		t.Fatal(err)
	}
	skill, err := voice.CleanSkill(out)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Logf("%v，%d 字，%d 則範例回覆", time.Since(t0).Round(time.Second), len([]rune(skill)), strings.Count(skill, "\n> "))
}

const skill = "---\nname: my-tone\ndescription: x\n---\n- 一則三到八個字，常拆成兩則連發\n- 不打句號，不用「嗎」結尾\n- 句尾常用欸、啦、吧\n- 偶爾用 😂\n> 蛤\n> 我看天氣欸\n"

func TestLiveQuiz(t *testing.T) {
	r := result(t)
	t0 := time.Now()
	out, err := once(context.Background(), agy.Chatter, voice.QuizPrompt(skill, r.Questions, nil, ""), nil)
	if n := len(voice.ParseQuiz(out, r.Questions)); err != nil || n < len(r.Questions)*3/4 {
		t.Errorf("題目只答了 %d／%d：%v", n, len(r.Questions), err)
	}
	t.Log(time.Since(t0).Round(time.Second))
}

func TestLiveChat(t *testing.T) {
	result(t)
	s, err := agy.Start(agy.Chatter)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i, q := range []string{"你在幹嘛", "我今天超累", "週末要不要出去走走"} {
		t0, msg := time.Now(), q
		if i == 0 {
			msg = voice.ChatPrompt(skill, "", nil, q, "")
		}
		a, err := s.Ask(context.Background(), msg, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s → %q（%v）", q, a, time.Since(t0).Round(100*time.Millisecond))
	}
}

// once 開一段對話、問一句就關掉。
func once(ctx context.Context, model, prompt string, partial func(string)) (string, error) {
	s, err := agy.Start(model)
	if err != nil {
		return "", err
	}
	defer s.Close()
	return s.Ask(ctx, prompt, partial)
}
