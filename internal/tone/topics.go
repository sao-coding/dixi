package tone

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"dixi/internal/chat"
)

const (
	// MinTopicRank 是開話題至少這麼多次，才排「被接率」和寫進「平均幾成有人接」的比較。
	MinTopicRank = 5
	coldTopicCap = 5
)

// TopicWho 是一個人在群組裡開話題的表現。
type TopicWho struct {
	Talker           // N 是開話題次數
	Answered int     // 有人接的次數
	WaitSec  int     // 有人接的時候，平均多久有人回（秒）；沒人接過是 -1
	Replies  float64 // 有人接的時候，平均接了幾則
}

// Rate 是開的話題有百分之幾有人接。
func (w TopicWho) Rate() float64 { return percent(w.Answered, w.N) }

// TopicAvg 是群組裡其他成員開話題的平均表現。
type TopicAvg struct {
	People   int     // 有開過話題的其他人數
	Opens    float64 // 每個人平均開幾次話題
	N        int     // 其他人一共開了幾次話題
	Answered int     // 其中幾次有人接
	WaitSec  int     // 平均多久有人接（秒）；沒有是 -1
	Replies  float64 // 平均接了幾則
}

// Rate 是群組裡其他人開的話題，有百分之幾有人接。
func (a TopicAvg) Rate() float64 { return percent(a.Answered, a.N) }

// ColdTopic 是你開的、沒人接的話題例子。
type ColdTopic struct {
	ConvID  string // 跳到完整對話用的對話編號
	Channel string // 整個伺服器一起看時，寫出是哪個頻道
	T       int64
	Text    string
	Start   string // 給 Search/Open 定位用；非文字則是空字串
	text    bool   // 只有排序時用
}

// Topics 是一個群組或頻道裡「誰開話題、有沒有人接」的統計。
type Topics struct {
	OpenMin, OpenMax   int         // 安靜超過幾分鐘算開話題（依群組或各頻道熱度調整）
	Linked             bool        // 有人按了回覆，那些照回覆算
	ReplyMin, ReplyMax int         // 開話題後幾分鐘內有別人回算有人接
	Total              int         // 一共開了幾次話題
	Mine               TopicWho    // 你的表現（N == 0 表示這段時間沒開過）
	Others             TopicAvg    // 群組裡其他人的平均
	ByCount            []TopicWho  // 依開話題次數排（開過話題的人）
	ByRate             []TopicWho  // 依被接率排（至少開過 MinTopicRank 次）
	Cold               []ColdTopic // 你開的、沒人接的例子（最多 coldTopicCap 個）
}

// TopicRate 算百分比。
func TopicRate(answered, opens int) float64 { return percent(answered, opens) }

func topicThresholdsRange(c *chat.Conv, from, until int64) (openGap, replyWin time.Duration) {
	if len(c.Msgs) == 0 {
		return 30 * time.Minute, 15 * time.Minute
	}
	_, off := time.UnixMilli(c.Msgs[len(c.Msgs)-1].T).Zone()
	shift := int64(off-NightEnd*3600) * 1000
	days := map[int64]bool{}
	n := 0
	a, b := 0, len(c.Msgs)
	if from > 0 || until > 0 {
		hi := until
		if hi == 0 {
			hi = c.Msgs[b-1].T + 1
		}
		a, b = withinRange(c, from, hi)
	}
	for i := a; i < b; i++ {
		m := &c.Msgs[i]
		if chatted(m) {
			n++
			days[(m.T+shift)/86400e3] = true
		}
	}
	if d := len(days); d >= 3 {
		perDay := float64(n) / float64(d)
		switch {
		case perDay >= 40:
			return 20 * time.Minute, 15 * time.Minute
		case perDay < 5:
			return 60 * time.Minute, 30 * time.Minute
		}
	}
	return 30 * time.Minute, 15 * time.Minute
}

type topicEvent struct {
	opener   string
	t0       int64
	msg      chat.Msg
	answered bool
	waitSec  int
	replies  int
	at       int // 開話題的是第幾則
	active   bool
	linked   bool // 用到了平台寫明的回覆
}

// scanConvTopics 掃一段對話裡的開話題與接話。系統訊息、通話、自動回覆和機器人已事先略過。
func scanConvTopics(c *chat.Conv, since int64, key func(*chat.Conv, chat.Msg) string, emit func(openMin, replyMin int, ev topicEvent)) {
	scanConvTopicsRange(c, since, 0, key, emit)
}

func scanConvTopicsRange(c *chat.Conv, from, until int64, key func(*chat.Conv, chat.Msg) string, emit func(openMin, replyMin int, ev topicEvent)) {
	if c.Precision == "day" || c.OnlyMe {
		return
	}
	openGap, replyWin := topicThresholdsRange(c, from, until)
	openMs, replyMs := openGap.Milliseconds(), replyWin.Milliseconds()
	openMin, replyMin := int(openGap/time.Minute), int(replyWin/time.Minute)

	late := repliesTo(c, key)
	var cur topicEvent
	flush := func() {
		if x, ok := late[cur.at]; ok && cur.active && !cur.answered { // 超過時間才看到，但按了回覆
			cur.answered, cur.linked = true, true
			cur.waitSec, cur.replies = max(0, int((x-cur.t0)/1000)), 1
		}
		if cur.active && cur.t0 >= from && (until == 0 || cur.t0 < until) {
			emit(openMin, replyMin, cur)
		}
		cur = topicEvent{}
	}
	start := 0
	if from > 0 {
		start, _ = withinRange(c, from-openMs, from)
	}
	prevT := int64(0)
	for i := start; i < len(c.Msgs); i++ {
		m := c.Msgs[i]
		if until > 0 && m.T >= until+replyMs {
			break
		}
		if m.Kind == chat.System || m.Pic == chat.Call {
			continue
		}
		who := key(c, m)
		to := repliedTo(c, &c.Msgs[i])
		old := to >= 0 && c.Msgs[to].T < cur.t0 // 按了回覆，回的是這個話題之前的事
		if cur.active && m.T-cur.t0 <= replyMs && who != "" && who != cur.opener && !old && to != lost {
			cur.linked = cur.linked || to >= 0
			if !cur.answered {
				cur.answered = true
				cur.waitSec = max(0, int((m.T-cur.t0)/1000))
			}
			cur.replies++
		}
		if prevT == 0 || m.T-prevT >= openMs {
			flush()
			if other := to == lost || to >= 0 && key(c, c.Msgs[to]) != who; who != "" && !other { // 安靜很久之後回覆別人以前說的，不是開話題
				cur = topicEvent{opener: who, t0: m.T, msg: m, at: i, active: true}
			}
		}
		prevT = m.T
	}
	flush()
}

// repliesTo 是每一則最早被別人按回覆是什麼時候，只看同一段對話（6 小時內）。用第幾則查。
func repliesTo(c *chat.Conv, key func(*chat.Conv, chat.Msg) string) map[int]int64 {
	var out map[int]int64
	for i := range c.Msgs {
		m := &c.Msgs[i]
		if m.To == nil || m.T-m.To.T >= sessionGap.Milliseconds() {
			continue
		}
		j := repliedTo(c, m)
		if j < 0 {
			continue
		}
		if who := key(c, *m); who == "" || who == key(c, c.Msgs[j]) {
			continue
		}
		if out == nil {
			out = map[int]int64{}
		}
		if _, ok := out[j]; !ok {
			out[j] = m.T
		}
	}
	return out
}

// roomSpeakerKey 分辨群組裡每一則的說話者。空字串代表認不出是誰。
func roomSpeakerKey(c *chat.Conv, m chat.Msg) string {
	if m.Me {
		return myself
	}
	if c.Source == chat.DiscordSource {
		if strings.HasPrefix(m.Who, "Deleted User") {
			return ""
		}
		if i := strings.LastIndex(m.Who, "（"); i > 0 && strings.HasSuffix(m.Who, "）") {
			return m.Who[i+len("（") : len(m.Who)-len("）")]
		}
	}
	return m.Who
}

// mineTopics 算你在這些群組對話裡開了幾次話題、幾次有人接，給「說話習慣」總覽用。
func mineTopics(cs []*chat.Conv, since int64) (opens, replied int) {
	return mineTopicsRange(cs, since, 0)
}

func mineTopicsRange(cs []*chat.Conv, from, until int64) (opens, replied int) {
	for _, c := range cs {
		if !c.Room() || c.OnlyMe {
			continue
		}
		scanConvTopicsRange(c, from, until, roomSpeakerKey, func(_, _ int, ev topicEvent) {
			if ev.opener == myself {
				opens++
				if ev.answered {
					replied++
				}
			}
		})
	}
	return opens, replied
}

func coldPreview(m chat.Msg) (text, start string, isText bool) {
	if m.Kind == chat.Text {
		collapsed := strings.Join(strings.Fields(m.Text), " ")
		if rs := []rune(collapsed); len(rs) > 56 {
			collapsed = string(rs[:55]) + "…"
		}
		start = m.Text
		if rs := []rune(start); len(rs) > 40 {
			start = string(rs[:40])
		}
		return collapsed, start, true
	}
	what := map[chat.Pic]string{chat.Sticker: "貼圖", chat.Photo: "照片", chat.Video: "影片", chat.Gif: "GIF", chat.Audio: "語音訊息", chat.Link: "連結", chat.File: "檔案"}[m.Pic]
	if what == "" {
		what = "圖片、貼圖或連結"
	}
	return "（" + what + "）", "", false
}

// topicsOf 算出群組或頻道的「誰開話題、有沒有人接」。
func topicsOf(cs []*chat.Conv, since int64, key func(*chat.Conv, chat.Msg) string, person func(string, int) Talker) *Topics {
	type acc struct {
		n, answered int
		waitSum     int64
		replySum    int
	}
	stats := map[string]*acc{}
	var cold []ColdTopic
	var openMin, openMax, replyMin, replyMax int
	linked := false

	for _, c := range cs {
		scanConvTopics(c, since, key, func(om, rm int, ev topicEvent) {
			if openMin == 0 || om < openMin {
				openMin = om
			}
			openMax = max(openMax, om)
			if replyMin == 0 || rm < replyMin {
				replyMin = rm
			}
			replyMax = max(replyMax, rm)
			linked = linked || ev.linked

			a := stats[ev.opener]
			if a == nil {
				a = &acc{}
				stats[ev.opener] = a
			}
			a.n++
			if ev.answered {
				a.answered++
				a.waitSum += int64(ev.waitSec)
				a.replySum += ev.replies
			} else if ev.opener == myself {
				text, start, isText := coldPreview(ev.msg)
				ch := ""
				if c.Server() {
					ch = c.Channel
				}
				cold = append(cold, ColdTopic{ConvID: threadOf(c), Channel: ch, T: ev.t0, Text: text, Start: start, text: isText})
			}
		})
	}
	if len(stats) == 0 {
		return nil
	}

	buildWho := func(k string, a *acc) TopicWho {
		w := TopicWho{Talker: person(k, a.n), Answered: a.answered, WaitSec: -1}
		if a.answered > 0 {
			w.WaitSec = int(math.Round(float64(a.waitSum) / float64(a.answered)))
			w.Replies = round1(float64(a.replySum) / float64(a.answered))
		}
		return w
	}

	out := &Topics{
		OpenMin: openMin, OpenMax: openMax,
		ReplyMin: replyMin, ReplyMax: replyMax,
		Linked: linked,
		Mine:   TopicWho{Talker: Talker{Name: "你", Me: true}, WaitSec: -1},
		Others: TopicAvg{WaitSec: -1},
	}

	var othWaitSum int64
	var othReplySum int
	for _, k := range slices.Sorted(maps.Keys(stats)) { // 同名又一樣多的，每次都要照同樣的順序
		a := stats[k]
		out.Total += a.n
		w := buildWho(k, a)
		out.ByCount = append(out.ByCount, w)
		if w.N >= MinTopicRank {
			out.ByRate = append(out.ByRate, w)
		}
		if k == myself {
			out.Mine = w
		} else {
			out.Others.People++
			out.Others.N += a.n
			out.Others.Answered += a.answered
			othWaitSum += a.waitSum
			othReplySum += a.replySum
		}
	}
	if out.Others.People > 0 {
		out.Others.Opens = round1(float64(out.Others.N) / float64(out.Others.People))
	}
	if out.Others.Answered > 0 {
		out.Others.WaitSec = int(math.Round(float64(othWaitSum) / float64(out.Others.Answered)))
		out.Others.Replies = round1(float64(othReplySum) / float64(out.Others.Answered))
	}

	slices.SortStableFunc(out.ByCount, func(a, b TopicWho) int {
		return cmp.Or(cmp.Compare(b.N, a.N), cmp.Compare(b.Answered, a.Answered), cmp.Compare(a.Name, b.Name))
	})
	slices.SortStableFunc(out.ByRate, func(a, b TopicWho) int {
		return cmp.Or(cmp.Compare(b.Rate(), a.Rate()), cmp.Compare(b.N, a.N), cmp.Compare(a.Name, b.Name))
	})
	slices.SortStableFunc(cold, func(a, b ColdTopic) int {
		if a.text != b.text {
			return map[bool]int{true: -1, false: 1}[a.text]
		}
		return cmp.Compare(b.T, a.T)
	})
	if len(cold) > coldTopicCap {
		cold = cold[:coldTopicCap]
	}
	for i := range cold {
		cold[i].text = false // 存起來再讀回來才會一樣
	}
	out.Cold = cold
	return out
}
