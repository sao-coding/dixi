package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"dixi/internal/chatfile"
	"dixi/internal/core"
)

// share 把聊天紀錄存成 dixi-chat 或 ChatLab。
func (c *cli) share() error {
	if c.format != "dixi-chat" && c.format != "chatlab" {
		return errors.New("--format 只能是 dixi-chat 或 chatlab")
	}
	if c.training || c.target != "" {
		return errors.New("存聊天紀錄時不能用 --training 和 --target。只要某個人的，用 --who")
	}
	o := core.Share{Private: c.private, ChatLab: c.format == "chatlab"}
	ps, err := c.People()
	if err != nil {
		return err
	}
	if c.who != "" {
		p, err := c.find(c.who)
		if err != nil {
			return err
		}
		o.Who = []string{p.ID}
	}
	sum := o.Sharing(ps)
	switch {
	case sum.Msgs == 0 && sum.Private > 0:
		return errors.New("標成私密的不會存出去。確定要存，再加上 --private")
	case sum.Msgs == 0:
		return errors.New("沒有可以存的聊天")
	}
	if c.to == "" {
		c.to = core.ShareName(o.ChatLab, sum.Chats == 1)
	}
	if !o.ChatLab && filepath.Ext(c.to) == "" {
		c.note("沒有寫 .zip，會存成資料夾")
	}
	if o.ChatLab {
		c.note("正在算存成 ChatLab 會少掉什麼")
		plan, err := c.PlanShare(c.ctx, o, nil)
		if err != nil {
			return err
		}
		c.note("%d 個聊天、%d 則。ChatLab 放不下這些，存出去就沒有了：", plan.Chats, plan.Msgs)
		for _, l := range plan.Losses {
			c.note("  %s：%d %s", l.Text, l.Count, core.LossUnit(l.Code))
		}
		if len(plan.Losses) == 0 {
			c.note("  沒有，全部都放得下")
		}
		c.note("要完整保存，用 --format dixi-chat")
	} else {
		c.note("%d 個聊天、%d 則", sum.Chats, sum.Msgs)
	}
	if sum.Private > 0 {
		c.note("有 %d 個標成私密或整個不算的沒有放進去。要一起存就加上 --private", sum.Private)
	}
	c.note("檔案沒有加密，拿到的人都看得到內容。照片和影片的原檔不在裡面")
	if err := c.ask("存出去？"); err != nil {
		return err
	}
	got, err := c.Share(c.ctx, c.to, o, false, nil)
	if err != nil {
		return err
	}
	if got.Skipped > 0 {
		c.note("有 %d 則的時間不合理，沒有存", got.Skipped)
	}
	c.say("存好了，%d 個聊天、%d 則：%s", got.Chats, got.Msgs, c.to)
	return nil
}

// validate 檢查檔案，只說哪裡錯，不印內容。
func (c *cli) validate() error {
	r, err := chatfile.Validate(c.ctx, c.args[0], chatfile.Limits{})
	if err != nil {
		return err
	}
	for _, i := range r.Issues.List {
		c.say("%s：%s", map[bool]string{true: "錯誤", false: "建議"}[i.Level == chatfile.Error], i)
	}
	if n := r.Issues.Errors + r.Issues.Warns - len(r.Issues.List); n > 0 {
		c.say("還有 %d 個沒有列出來", n)
	}
	kind := "dixi-chat"
	if r.ChatLab {
		kind = "ChatLab"
	}
	sum := fmt.Sprintf("%s，%d 個聊天、%d 個帳號、%d 則", kind, r.Chats, r.People, r.Messages)
	if !r.OK() {
		return fmt.Errorf("%s，有 %d 個地方不對", sum, r.Issues.Errors)
	}
	c.say("%s", strings.TrimSuffix(sum+"，格式正確。"+map[bool]string{true: fmt.Sprintf("另外有 %d 個建議", r.Issues.Warns)}[r.Issues.Warns > 0], "。"))
	return nil
}
