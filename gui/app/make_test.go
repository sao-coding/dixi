package app_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"dixi/gui/app"
	"dixi/gui/guitest"
)

const firstSkill = "---\nname: my-tone\ndescription: 用我的口吻回聊天訊息。\n---\n\n# 說話方式\n- 一次回一到三則，不打句號。\n"

// 驗證第 3 層 Changed 時會先用新 skill 重新作答，Better 不會拿到舊 skill 的 s.Answers；
// 且 Better 失敗時仍會保留第 3 層的 Cards/Contrast/Hypos 並採用 built.Skill。
func TestImproveReanswersAndKeepsLayer3OnBetterFail(t *testing.T) {
	t.Run("reanswer before better", func(t *testing.T) {
		r, _, logPath := guitest.Ready(t)
		stale := map[string][]string{}
		for _, q := range r.App.State.Peek().Questions() {
			stale[q.ID] = []string{"舊版答案～～～"}
		}
		r.App.Edit(func(s *app.Saved) {
			s.Adopt(firstSkill, "第一次做", "m", stale)
		})
		r.App.Improve(1)
		r.WaitUpTo(40*time.Second, "自動改完", func() bool { return !r.App.Tune.Peek() })

		st := r.App.State.Peek()
		if len(st.Cards) == 0 || len(st.Hypos) == 0 {
			t.Fatalf("第 3 層結果沒存下來：cards=%d hypos=%d", len(st.Cards), len(st.Hypos))
		}
		if !strings.Contains(st.Skill, "改過的第二版") {
			t.Fatalf("沒有採用改好的版本：%s", st.Skill)
		}
		// 確認採用版本的答案是新 skill 回答的，不是舊的 s.Answers
		for id, a := range st.Answers {
			if strings.Contains(strings.Join(a, ""), "舊版答案") {
				t.Fatalf("題目 %s 還留著舊版答案：%v", id, a)
			}
		}
		sentBytes, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatal(err)
		}
		// 確認 Better 沒有用舊答案（含「～」，但新 skill 答的「可以啊／看你😂」不含「～」）當作 AI 腔差距
		sent := string(sentBytes)
		if i := strings.LastIndex(sent, "把差距補起來"); i >= 0 {
			lastRevise := sent[i:]
			if !strings.Contains(lastRevise, "剛才猜錯的例子") && strings.Contains(lastRevise, "舊版答案") {
				t.Errorf("Better 拿到了舊答案：%s", lastRevise)
			}
			if !strings.Contains(lastRevise, "剛才猜錯的例子") && strings.Contains(lastRevise, "AI 這次用了、我幾乎不用的詞") && strings.Contains(lastRevise, "- ～（") {
				t.Errorf("Better 拿舊 skill 的答案算 AI 腔：\n%s", lastRevise)
			}
		}
	})

	t.Run("keep layer3 when better fails", func(t *testing.T) {
		r, _, logPath := guitest.Ready(t)
		t.Setenv("TONE_FAKE_AGY_FAIL", "better")
		ans := map[string][]string{}
		for _, q := range r.App.State.Peek().Questions() {
			ans[q.ID] = []string{"好的，沒問題呢～我們可以一起去那邊走走。"}
		}
		r.App.Edit(func(s *app.Saved) {
			s.Adopt(firstSkill, "第一次做", "m", ans)
		})
		r.App.Improve(1)
		r.WaitUpTo(40*time.Second, "自動改結束", func() bool { return !r.App.Tune.Peek() })

		// 確認真的有走到 Better 並觸發假 AI 失敗
		sentBytes, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatal(err)
		}
		foundBetter := false
		for _, part := range strings.Split(string(sentBytes), "\n=====\n") {
			if strings.Contains(part, "把差距補起來") && !strings.Contains(part, "剛才猜錯的例子") {
				foundBetter = true
				break
			}
		}
		if !foundBetter {
			t.Fatal("測試沒真的觸發 Better 失敗，檢查 FakeAgy 回覆是否已觸發差距")
		}

		// Better 失敗後仍要存下第 3 層的 Cards／Hypos，並採用 built.Skill（不是丟掉重跑）
		st := r.App.State.Peek()
		if len(st.Cards) == 0 || len(st.Hypos) == 0 {
			t.Fatalf("Better 失敗後第 3 層結果丟掉了：cards=%d hypos=%d", len(st.Cards), len(st.Hypos))
		}
		if !strings.Contains(st.Skill, "改過的第二版") {
			t.Fatalf("Better 失敗後沒有採用 built.Skill：%s", st.Skill)
		}
		if len(st.Versions) < 2 {
			t.Fatalf("Better 失敗後沒有把 built.Skill 存成新版本：只有 %d 版", len(st.Versions))
		}
		for id, a := range st.Answers {
			if strings.Contains(strings.Join(a, ""), "沒問題呢～") {
				t.Fatalf("題目 %s 還留著舊版答案：%v", id, a)
			}
		}
	})
}
