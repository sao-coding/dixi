package chat

import (
	"strings"
	"testing"
)

// 簡體介面寫進對話裡的句子。全部虛構，照繁體句型寫的。
func TestHansNotices(t *testing.T) {
	for _, s := range []string{
		"小林已新增内容到珍藏分类：旅行", "小林创建了珍藏分类：旅行", "小林建立了“旅行”精选集", "小林已添加内容到精选集：旅行", "小林分享了 2 条限时动态。",
		"小林刚刚玩了游戏，轮到你了！", "小林还剩 3 球。现在轮到 阿哲。", "小林犯规！阿哲 可打自由球。", "小林打败 阿哲！阿哲 会想重比吗？",
		"小林挑战你进行一场 8 号球比赛", "小林在花园以 1,200 分刷新个人纪录！", "小林现在是花园排行榜的首位！", "小林邀请阿哲在花园进行对战。",
		"小林退出了此群组。", "小林加入此群聊。", "小林创建了群组。", "小林创建了群聊。", "小林已将阿哲从群组中移除。", "小林从群组移除了阿哲。",
		"小林添加了 3 位参与者。", "小林将群聊命名为周末小队。", "小林已将阿哲设为群组管理员。", "小林开启了成员审核功能，管理员会审核群组加入申请。",
		"小林已开始通话。", "小林已停止分享视频。", "小林已将通话提醒时间更新为 晚上八点。", "小林已将阿哲添加到 Messenger。",
		"小林刚加入了 Messenger。", "小林和阿哲现在可以看到对方了。", "小林置顶了一条消息。", "1 位联系人创建了群组。",
	} {
		if noticeOf(Msg{Who: "小林", Text: s}) == "" {
			t.Errorf("沒認出 %q", s)
		}
	}
	for _, s := range []string{"你创建了提醒：明天交报告", "你通过链接进入此对话，且对方可以看见你使用该链接。", "你使用 m.me/abc 开启了此对话。"} {
		if noticeOf(Msg{Who: "我", Me: true, Text: s}) == "" {
			t.Errorf("沒認出 %q", s)
		}
	}
	for _, s := range []string{"他退群了", "你转发一下", "我刚加入了群聊", "他把我移出群聊了", "我分享了几条限时动态给你看。", "我们现在可以看到对方了。",
		"你已开始通话了吗", "我刚刚玩了游戏，轮到你了！", "他创建了群组。然后就跑了"} {
		if why := noticeOf(Msg{Who: "小林", Text: s}); why != "" {
			t.Errorf("真人的話 %q 被當成%s", s, why)
		}
	}
}

func TestHansShareNote(t *testing.T) {
	c := &Conv{Source: "instagram"}
	for s, story := range map[string]bool{"小林发送了附件": false, "你分享了 1 则限时动态": false, "小林分享了一个帖子": false, "这个好可爱": true} {
		if got := (Msg{Kind: Media, Pic: Link, Text: s}).Story(c); got != story {
			t.Errorf("%q：%v", s, got)
		}
	}
}

// 簡體常用詞不當人名遮；真的名字、電話、網址照樣遮。
func TestHansCommonWords(t *testing.T) {
	n := NewNames()
	for _, w := range []string{"开心", "我们", "用户", "陈丽华", "丽华", "小林"} {
		n.put(w)
	}
	for _, w := range []string{"开心", "我们", "用户"} {
		if n.Set[w] {
			t.Errorf("%q 不該當人名", w)
		}
	}
	for _, s := range []string{"陈丽华来了", "丽华来了", "小林来了", "打 0912345678 给我"} {
		if !n.Private(s) {
			t.Errorf("%q 有個資", s)
		}
	}
	if n.Private(strings.Repeat("我们开心", 3)) {
		t.Error("常用詞被當個資")
	}
}
