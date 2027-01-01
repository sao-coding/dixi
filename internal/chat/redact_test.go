package chat

import (
	"slices"
	"strings"
	"testing"
)

// 繁體擋得到的，簡體也要擋得到。少一種寫法，那段話就會送給 AI。
func TestPrivateBothScripts(t *testing.T) {
	n := NewNames()
	for _, x := range [][2]string{
		{"密碼", "密码"}, {"驗證碼", "验证码"}, {"身份證", "身份证"}, {"護照", "护照"}, {"帳號", "账号"}, {"帳號", "帐号"}, {"帳戶", "账户"},
		{"匯款", "汇款"}, {"轉帳", "转账"}, {"銀行", "银行"}, {"提款", "取款"}, {"欠他錢", "欠他钱"}, {"借一點錢", "借一点钱"}, {"薪水", "工资"},
		{"醫院", "医院"}, {"診所", "诊所"}, {"看醫生", "看医生"}, {"確診", "确诊"}, {"憂鬱", "忧郁"}, {"憂鬱", "抑郁"}, {"焦慮症", "焦虑症"},
		{"吃藥", "吃药"}, {"藥物", "药物"}, {"自殺", "自杀"}, {"自殘", "自残"}, {"懷孕", "怀孕"}, {"月經", "月经"}, {"驗孕", "验孕"}, {"墮胎", "堕胎"}, {"墮胎", "流产"},
		{"喪禮", "丧礼"}, {"喪禮", "葬礼"}, {"告別式", "告别式"}, {"離婚", "离婚"}, {"出軌", "出轨"}, {"做愛", "做爱"}, {"約炮", "约炮"},
		{"保險套", "保险套"}, {"保險套", "避孕套"}, {"保險套", "安全套"}, {"性愛", "性爱"}, {"性慾", "性欲"}, {"性騷擾", "性骚扰"}, {"雞雞", "鸡鸡"},
		{"5 號", "5 号"}, {"12樓", "12楼"}, {"3號", "3栋"}, {"3號", "2单元"}, {"example.tw", "example.cn"},
	} {
		for _, w := range x {
			if !n.Private("我的" + w + "呢") {
				t.Errorf("沒擋到「%s」", w)
			}
		}
	}
	for _, s := range []string{"今天吃什么", "我觉得可以", "好累但是好开心", "周末要不要出门", "没关系啦", "這樣也可以", "安全到家", "工作好多"} {
		if n.Private(s) {
			t.Errorf("一般的話也擋了「%s」", s)
		}
	}
}

func TestContactVsPrivate(t *testing.T) {
	n := NewNames()
	n.Add("王大明")
	for _, s := range []string{"https://example.com", "a@b.com", "@someone", "0912345678", "０９１２３４５６７８", "中正路 88 號", "中正路上"} {
		if !Contact(s) || !n.Private(s) {
			t.Errorf("聯絡方式 %q 應該同時被 Contact 與 Private 擋下", s)
		}
	}
	for _, s := range []string{"我跟大明去吃飯", "王大明來了", "我昨天去醫院看醫生", "忘記密碼了", "今天天氣不錯"} {
		if Contact(s) {
			t.Errorf("非聯絡方式 %q 不該被 Contact 擋下", s)
		}
	}
	for _, s := range []string{"我跟大明去吃飯", "我昨天去醫院看醫生", "忘記密碼了"} {
		if !n.Private(s) {
			t.Errorf("挑詞用的 Private 仍應擋下 %q", s)
		}
	}
}

func TestSuspectsBothScripts(t *testing.T) {
	for _, x := range []string{"王老师", "陈学长", "林学姐", "复旦大学", "实验小学", "虹桥车站"} {
		if got := Suspects([]string{x}); !slices.ContainsFunc(got, func(w string) bool { return strings.Contains(x, w) }) {
			t.Errorf("「%s」沒列出來：%v", x, got)
		}
	}
	if got := Suspects([]string{"两个小时", "小声点", "看小说", "老板来了", "老实讲"}); len(got) > 0 {
		t.Errorf("一般的字也列出來了：%v", got)
	}
}
