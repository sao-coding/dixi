package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"dixi/internal/ai"
	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/voice"
)

// MinExamples 是做得出語氣的最少對話數。
const MinExamples = 10

// Write 請 AI 寫出 SKILL.md。partial 會收到目前寫了幾個字。
func (c *Core) Write(ctx context.Context, s *State, partial func(int)) (string, error) {
	if s.Result == nil || len(s.Examples()) < MinExamples {
		return "", errors.New("留下的對話太少，至少要 10 段才學得出來。")
	}
	return c.write(ctx, s, s.Prompt(), partial)
}

// Revise 把量到的差距交給 AI 改一版。
func (c *Core) Revise(ctx context.Context, s *State, skill string, gaps []tone.Gap, partial func(int)) (string, error) {
	return c.write(ctx, s, voice.RevisePrompt(chat.ApplyMasks(skill, s.Masks), gaps, s.WritingLang(), s.AIWords()...), partial)
}

// Caught 從 AI 的考卷裡抓 AI 腔，只在本機數，不送出任何內容。抓到的用 State.Catch 記下。
func (c *Core) Caught(s *State, ans map[string][]string) ([]tone.AIWord, error) {
	if s.Result == nil {
		return nil, nil
	}
	lib, err := c.from(s.Target)
	if err != nil {
		return nil, err
	}
	return tone.Catch(lib, s.Result.Profile.Avoid, s.Masks, s.Questions(), ans), nil
}

var avoidSectionRE = regexp.MustCompile(`(?m)^#+[ \t]*不要這樣[^\n]*\n(?:[^#\n][^\n]*\n?|\n)*`)

// AvoidSection 是檔案裡「不要這樣」那一節，不含依據。
func AvoidSection(skill string) string {
	return strings.Join(avoidSectionRE.FindAllString(voice.NoEvidence(skill), -1), "")
}

// Unwritten 是考試抓到、這次 AI 用了、檔案的「不要這樣」還沒寫的詞。
func Unwritten(skill string, ws []tone.AIWord) (out []string) {
	section := AvoidSection(skill)
	for _, w := range ws {
		if w.Hits > 0 && !strings.Contains(section, w.Word) {
			out = append(out, w.Word)
		}
	}
	return out
}

func (c *Core) write(ctx context.Context, s *State, prompt string, partial func(int)) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Minute)
	defer cancel()
	set := c.Settings()
	out, err := ai.Once(ctx, set.Provider(), set.WriterModel(), prompt, func(t string) {
		if partial != nil {
			partial(len([]rune(t)))
		}
	})
	if err == nil {
		out, err = voice.CleanSkill(out)
	}
	if err != nil {
		return "", err
	}
	return voice.Stamp(voice.KeepFixes(out, s.Fixes, s.Masks), set.FileName(), s.Name), nil
}

// Answer 請 AI 用這份檔案回答考題。看不到本人當時怎麼回。
func (c *Core) Answer(ctx context.Context, s *State, skill string) (map[string][]string, error) {
	qs := s.Questions()
	if len(qs) == 0 {
		return nil, errors.New("沒有可以出題的對話。")
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	set := c.Settings()
	out, err := ai.Once(ctx, set.Provider(), set.ChatterModel(), voice.QuizPrompt(skill, qs, s.Masks, s.WritingLang()), nil)
	if err != nil {
		return nil, err
	}
	ans := voice.ParseQuiz(out, qs)
	if len(ans) == 0 {
		return nil, errors.New("AI 沒有出好題目，請再試一次。")
	}
	return ans, nil
}

// MaxRounds 是自動檢查最多改幾次。
const MaxRounds = 2

// Better 照差距改一版再考一次：標點字數差得明顯，或是考到檔案還沒寫的 AI 腔，才改。真的比較像才回傳新的，否則 ok 是 false，原本的留著用。
func (c *Core) Better(ctx context.Context, s *State, skill string, ans map[string][]string) (string, map[string][]string, bool, error) {
	found, err := c.Caught(s, ans)
	if err != nil {
		return skill, ans, false, err
	}
	t := *s // 改版前後要用同一份清單量，也不動呼叫的人那一份
	t.Catch(found)
	gaps := t.gapsOf(ans)
	if len(gaps) == 0 || gaps[0].Off() < 1 && len(Unwritten(skill, found)) == 0 {
		return skill, ans, false, nil // 已經夠像了
	}
	next, err := c.Revise(ctx, &t, skill, gaps, nil)
	if err != nil {
		return skill, ans, false, err
	}
	got, err := c.Answer(ctx, s, next)
	if err != nil {
		return skill, ans, false, err
	}
	// 有答到的題數差太多就不能比
	if len(got)*10 < len(ans)*8 || tone.Distance(t.gapsOf(got)) >= tone.Distance(gaps) {
		return skill, ans, false, nil
	}
	return next, got, true, nil
}

// ---------- 匯出 ----------

// ExportTraining 寫出微調用的資料集：train.jsonl 給模型學，eval.jsonl 是驗證用的（不給模型學，也不碰考試那份）。
func (c *Core) ExportTraining(s *State, dir string) (train, eval int, err error) {
	c.data.Lock()
	defer c.data.Unlock()
	if err := c.pairs(s); err != nil {
		return 0, 0, err
	}
	for _, x := range []struct {
		name  string
		pairs []tone.Pair
	}{{"train.jsonl", c.pool.train}, {"eval.jsonl", c.pool.valid}} {
		if err := toFile(filepath.Join(dir, x.name), func(w io.Writer) error { return voice.WriteTraining(w, x.pairs, s.Masks) }); err != nil {
			return 0, 0, err
		}
	}
	return len(c.pool.train), len(c.pool.valid), nil
}

// ExportSkill 寫出 SKILL.md 和純文字的 system-prompt.md。
func ExportSkill(s *State, dir string) error {
	if s.Skill == "" {
		return errors.New("還沒有做出成品。")
	}
	skill := chat.ApplyMasks(s.Skill, s.Masks) // 帶出去的照樣遮
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skill), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "system-prompt.md"), []byte(voice.SystemPrompt(skill)), 0o644)
}

func toFile(p string, fn func(io.Writer) error) error {
	f, err := os.Create(p)
	if err != nil {
		return fmt.Errorf("存不了 %s：%w", filepath.Base(p), err)
	}
	if err := fn(f); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
