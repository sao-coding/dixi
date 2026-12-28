package voice_test

import (
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/voice"
)

const skill = "---\nname: my-tone\ndescription: 用我的口吻回訊息\n---\n\n"

func TestSkillFile(t *testing.T) {
	body := skill + strings.Repeat("一次回一到三則。", 40)
	got, err := voice.CleanSkill("好的，這是檔案：\n" + body)
	if err != nil || !strings.HasPrefix(got, "---\nname: my-tone") {
		t.Error(err, got[:min(30, len(got))])
	}
	if got, err = voice.CleanSkill("```markdown\n" + body + "\n```"); err != nil || strings.Contains(got, "```") {
		t.Error("沒拿掉程式碼外殼", err)
	}
	if _, err = voice.CleanSkill("抱歉，我無法完成"); err == nil {
		t.Error("不完整的檔案應該要報錯")
	}
	got = voice.AddFix(voice.AddFix(body, voice.Fix{They: "在嗎", Mine: "在\n幹嘛"}), voice.Fix{They: "吃飯", Mine: "好"})
	if strings.Count(got, "本人糾正過的回覆") != 1 || !strings.Contains(got, "> 在\n> 幹嘛\n") || !strings.Contains(got, "> 好") {
		t.Error(got)
	}
	if sp := voice.SystemPrompt(got); strings.Contains(sp, "description:") || !strings.HasPrefix(sp, "一次回") {
		t.Error("system prompt 還留著 frontmatter")
	}
}

func TestParseQuiz(t *testing.T) {
	qs := []tone.Pair{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	got := voice.ParseQuiz("```json\n{\"n\":1,\"reply\":[\"好\"]}\n{\"n\":2,\"reply\":[]}\n{\"n\":9,\"reply\":[\"x\"]}\n{\"n\":3,\"reply\":[\"蛤\",\"真假\"]},\n```", qs)
	if len(got) != 2 || got["a"][0] != "好" || len(got["c"]) != 2 {
		t.Error(got)
	}
}

func TestStamp(t *testing.T) {
	body := skill + "# 說話方式\n- 不打句號〔依據：句號 2，別人 14〕\n"
	got := voice.Stamp(voice.Stamp(body, "tone-a", "林小華"), "tone-b", "林小華")
	if !strings.Contains(got, "name: tone-b\n") || strings.Count(got, "林小華") != 1 || !strings.Contains(got, "本人同意") {
		t.Error(got)
	}
	if s := voice.SystemPrompt(got); strings.Contains(s, "依據") || !strings.Contains(s, "- 不打句號\n") || !strings.Contains(s, "林小華") {
		t.Error("純文字版不對：", s)
	}
	for _, s := range []string{voice.ChatPrompt(got, chat.Family, nil, "嗨", ""), voice.QuizPrompt(got, nil, nil, ""), voice.RevisePrompt(got, nil, "")} {
		if strings.Contains(s, "林小華") {
			t.Error("名字送出去了")
		}
	}
	if !strings.Contains(voice.ChatPrompt(got, chat.Family, nil, "嗨", ""), "家人傳來：\n嗨") {
		t.Error("沒有告訴 AI 對方是家人")
	}
	if s := voice.Stamp(got, "x", ""); strings.Contains(s, "林小華") {
		t.Error("說明拿不掉")
	}
}
