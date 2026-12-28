package say

import (
	"fmt"
	"math"
	"strings"

	"dixi/internal/tone"
	"dixi/locales"
)

// TopicShareText 把百分比說成「幾成」，英文是百分比。
func TopicShareText(rate float64) string {
	switch {
	case rate <= 0:
		return locales.PeopleShareNone()
	case rate < 5:
		return locales.PeopleShareLow()
	case rate >= 95 && rate < 100:
		return locales.PeopleShareHigh()
	case rate >= 100:
		return locales.PeopleShareAll()
	}
	return locales.PeopleShareTenths(fmt.Sprintf("%.0f", math.Round(rate/10)))
}

// WhereCode 把「群組」「伺服器」「頻道」換成代號 group、server、channel。
func WhereCode(where string) string {
	switch where {
	case "伺服器", "server":
		return "server"
	case "頻道", "channel":
		return "channel"
	}
	return "group"
}

func TopicRuleText(t *tone.Topics) string {
	if t.Linked {
		return locales.UiThen(topicRule(t), locales.TopicLinked())
	}
	return topicRule(t)
}

func topicRule(t *tone.Topics) string {
	if t.OpenMin == t.OpenMax && t.ReplyMin == t.ReplyMax {
		return locales.TopicRule(fmt.Sprint(t.OpenMin), fmt.Sprint(t.ReplyMin))
	}
	return locales.TopicRuleRange(fmt.Sprint(t.OpenMin), fmt.Sprint(t.OpenMax), fmt.Sprint(t.ReplyMin), fmt.Sprint(t.ReplyMax))
}

// TopicConclusion 一句話說你開的話題有沒有人接。where 見 WhereCode。
func TopicConclusion(t *tone.Topics, where string) string {
	where = WhereCode(where)
	if t.Mine.N == 0 {
		return locales.TopicNone(where)
	}
	if t.Mine.N < tone.MinTopicRank {
		return locales.TopicFew(fmt.Sprint(t.Mine.N), fmt.Sprint(t.Mine.Answered))
	}
	if t.Mine.Answered == 0 {
		return locales.TopicNoReply()
	}
	r := t.Mine.Rate()
	rate, share := "some", TopicShareText(r)
	if r >= 100 {
		rate = "every"
	}
	if English() && share != "" {
		share = strings.ToLower(share[:1]) + share[1:]
	}
	cmp := "none"
	if t.Others.N >= tone.MinTopicRank {
		switch oth := t.Others.Rate(); {
		case r-oth >= 5:
			cmp = "higher"
		case oth-r >= 5:
			cmp = "lower"
		default:
			cmp = "same"
		}
	}
	return locales.TopicYours(rate, share, cmp, where)
}
