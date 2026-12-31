package voice_test

import (
	"fmt"
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/voice"
)

func makePair(id, rel, they, reply string, t int64) tone.Pair {
	return tone.Pair{
		ID:       id,
		Relation: rel,
		T:        t,
		Context:  []tone.Turn{{Msgs: []string{they}}},
		Reply:    []string{reply},
	}
}

func TestMixOrderDedupeLengthAndSeed(t *testing.T) {
	pairs := []tone.Pair{
		// 相近的（含重複回覆，用來驗證不會重挑）
		makePair("n1", chat.Friend, "週末要不要去吃拉麵", "拉麵可以啊好久沒吃", 100),
		makePair("n2", chat.Friend, "那拉麵店幾點開門", "好像五點半就開門了", 99),
		// 太短和太長（中位數約 9 字，1 字太短、超過 18 字太長）
		makePair("short1", chat.Friend, "你睡了嗎", "嗯", 98),
		makePair("long1", chat.Friend, "今天工作怎樣", "今天開了三個會議然後下午還改了一堆文件弄到快八點才吃飯真的累爆", 97),
		// 同關係（朋友）的平淡往來：足夠 4 則
		makePair("f1", chat.Friend, "天氣好像要變冷", "對啊記得多穿外套", 96),
		makePair("f2", chat.Friend, "你到家了嗎", "剛到正在洗澡等下", 95),
		makePair("f3", chat.Friend, "等下要不要打電動", "晚一點大概九點半", 94),
		makePair("f4", chat.Friend, "這部片好像不錯", "週末有空來去看看", 93),
		// 同回覆文字但不同 ID，也要避開重複
		makePair("f4-dup", chat.Friend, "那部電影如何", "週末有空來去看看", 92),
		// 其他關係（家人）的平淡往來
		makePair("m1", chat.Family, "晚上回家吃飯嗎", "今天在外面吃不用留", 91),
		makePair("m2", chat.Family, "記得去拿包裹喔", "好喔等下順路去領", 90),
		makePair("m3", chat.Family, "冷氣記得關掉", "我有記得關掉了啦", 89),
		// 工作關係只有 1 則，用來測不夠時補其他關係
		makePair("w1", chat.Work, "明天報告準備好了嗎", "大致弄好明天再對一次", 88),
	}
	x := voice.NewIndex(pairs)

	// 1. 同關係優先：friend 平淡的有 4 則，要挑 4 則時應全部是 friend
	like, calm := x.MixSplit("週末拉麵", chat.Friend, 2, 4, voice.Seed("週末拉麵"))
	if len(like) == 0 {
		t.Fatal("沒找到相近的")
	}
	if len(calm) != 4 {
		t.Fatalf("平淡往來應挑滿 4 則，實際 %d", len(calm))
	}
	seenID := map[string]bool{}
	seenReply := map[string]bool{}
	for _, p := range like {
		seenID[p.ID] = true
		seenReply[strings.Join(p.Reply, "|")] = true
	}
	for _, p := range calm {
		if p.Relation != chat.Friend {
			t.Errorf("同關係夠時應全挑 friend，挑到 %s (%s)", p.ID, p.Relation)
		}
		if p.ID == "short1" || p.ID == "long1" {
			t.Errorf("平淡往來不該挑到太短或太長：%s", p.ID)
		}
		if seenID[p.ID] || seenReply[strings.Join(p.Reply, "|")] {
			t.Errorf("重複挑到：%s (%v)", p.ID, p.Reply)
		}
		seenID[p.ID] = true
		seenReply[strings.Join(p.Reply, "|")] = true
	}

	// 2. 同關係不夠時，用其他關係補齊
	_, workCalm := x.MixSplit("完全不相干的詞彙", chat.Work, 2, 4, voice.Seed("完全不相干的詞彙"))
	if len(workCalm) != 4 {
		t.Fatalf("work 不夠時應從其他關係補到 4 則，實際 %d", len(workCalm))
	}
	hasWork, hasOther := false, false
	seenWork := map[string]bool{}
	for _, p := range workCalm {
		if seenWork[p.ID] {
			t.Errorf("補齊時重複：%s", p.ID)
		}
		seenWork[p.ID] = true
		if p.Relation == chat.Work {
			hasWork = true
		} else {
			hasOther = true
		}
		if p.ID == "short1" || p.ID == "long1" {
			t.Errorf("補齊時不該挑到太短或太長：%s", p.ID)
		}
	}
	if !hasWork || !hasOther {
		t.Errorf("應先挑 work 再補其他關係：hasWork=%v hasOther=%v", hasWork, hasOther)
	}

	// 3. 同一句重算結果一樣
	like1, calm1 := x.MixSplit("週末拉麵", chat.Friend, 3, 5, nil)
	like2, calm2 := x.MixSplit("週末拉麵", chat.Friend, 3, 5, nil)
	if fmt.Sprint(like1) != fmt.Sprint(like2) || fmt.Sprint(calm1) != fmt.Sprint(calm2) {
		t.Errorf("同一句重算結果不一樣")
	}

	// 4. Mix 回傳兩段接在一起
	mixed := x.Mix("週末拉麵", chat.Friend, 3, 5, nil)
	if len(mixed) != len(like1)+len(calm1) {
		t.Fatalf("Mix 長度不符：%d vs %d+%d", len(mixed), len(like1), len(calm1))
	}
	for i, p := range append(append([]tone.Pair{}, like1...), calm1...) {
		if mixed[i].ID != p.ID {
			t.Errorf("Mix 第 %d 則不符：%s vs %s", i, mixed[i].ID, p.ID)
		}
	}

	// 5. RecallText 和 GhostRecallText 分辨兩段標題
	txt := voice.RecallText(like1, calm1, []chat.Mask{{Word: "拉麵", Label: "［某事］"}})
	if !strings.Contains(txt, "相近的往來：") || !strings.Contains(txt, "平常的往來：") {
		t.Errorf("RecallText 缺少兩段標題：%s", txt)
	}
	if strings.Contains(txt, "拉麵") {
		t.Errorf("RecallText 沒有遮字：%s", txt)
	}
	if s := voice.RecallText(nil, calm1, nil); strings.Contains(s, "相近的往來：") || !strings.Contains(s, "平常的往來：") {
		t.Errorf("只有平常往來時標題不對：%s", s)
	}
	if s := voice.RecallText(nil, nil, nil); s != "" {
		t.Errorf("都是空的時候應回空字串：%s", s)
	}

	gtxt := voice.GhostRecallText(like1, calm1, []chat.Mask{{Word: "拉麵", Label: "［某事］"}})
	if !strings.Contains(gtxt, "相近的：") || !strings.Contains(gtxt, "平常的：") || strings.Contains(gtxt, "拉麵") {
		t.Errorf("GhostRecallText 格式不對：%s", gtxt)
	}
	if s := voice.GhostRecallText(nil, nil, nil); s != "" {
		t.Errorf("GhostRecallText 都是空的時候應回空字串：%s", s)
	}
}

func TestMixSplitEmptyRelationCountsAsFriend(t *testing.T) {
	pairs := []tone.Pair{
		// 沒標關係（Relation == ""）應算進 friend 池
		makePair("u1", "", "天氣好像要變冷", "對啊記得多穿外套", 100),
		makePair("u2", "", "你到家了嗎", "剛到正在洗澡等下", 99),
		makePair("u3", "", "等下要不要打電動", "晚一點大概九點半", 98),
		// 家人關係（長度也在平淡範圍內），用來確認 rel=friend 時不會誤拿家人補齊
		makePair("m1", chat.Family, "晚上回家吃飯嗎", "今天在外面吃不用留", 97),
		makePair("m2", chat.Family, "記得去拿包裹喔", "好喔等下順路去領", 96),
	}
	x := voice.NewIndex(pairs)
	_, calm := x.MixSplit("完全不相干的詞彙", chat.Friend, 0, 3, voice.Seed("完全不相干的詞彙"))
	if len(calm) != 3 {
		t.Fatalf("應從空關係池挑滿 3 則，實際 %d", len(calm))
	}
	for _, p := range calm {
		if p.Relation != "" {
			t.Errorf("空關係應視為 friend，但卻挑到了 %s (%s)", p.ID, p.Relation)
		}
	}
}
