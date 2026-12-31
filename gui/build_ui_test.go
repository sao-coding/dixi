package gui

import (
	"testing"
	"time"

	"dixi/gui/guitest"
	"dixi/internal/core"
	"dixi/locales"
)

func TestBuildUI(t *testing.T) {
	r, _, _ := guitest.Ready(t)
	r.App.Setting(func(s *core.Settings) { s.NoCheck = false })
	r.Click("AI 版的我")
	r.Click("做出 AI 版的我")
	r.Win.Advance(300 * time.Millisecond)
	r.See("多問 AI 約 8 到 20 輪")
	r.Shot("build-ask")
	r.App.Asking.Set(false)

	// 模擬建檔進行中，確認進度文字在聊天側欄和成品檔案頁都看得到
	r.App.Edit(func(s *core.State) { s.Skill = "---\nname: my-tone\n---\n\n# 說話方式\n- 不打句號\n" })
	r.App.Tune.Set(true)
	r.App.TuneStep.Set(locales.FileStepCards())
	r.Win.Advance(300 * time.Millisecond)
	r.See("第 4／5 步：找 AI 猜不像的錯誤示範")
	r.Shot("build-chat-step")

	r.Click("成品檔案")
	r.App.TuneStep.Set(locales.FileStepPick())
	r.Win.Advance(300 * time.Millisecond)
	r.See("第 5／5 步：重考並挑選分數最高的版本")
	r.Shot("build-file-step")
}
