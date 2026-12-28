package studio

import (
	"strings"

	"dixi/gui/say"
	"dixi/internal/lang"
	"dixi/internal/tone"
	"dixi/locales"
)

// internal/ 裡只有代筆和猜題這幾頁會寫到畫面上的中文。存的、比的、給 AI 看的都是原本的，顯示時才換。
var _ = say.Hear(
	say.As(lang.Name(tone.RuleContrast), say.Just(locales.PlaceRuleContrast)),
	say.As(lang.Name(tone.RuleFlat), say.Just(locales.PlaceRuleFlat)),
	say.As(lang.Name(tone.RuleHeads), say.Just(locales.PlaceRuleHeads)),
	say.As(lang.Name(tone.RuleList), say.Just(locales.PlaceRuleList)),
	say.As(lang.Name(tone.RuleEmoji), say.Just(locales.PlaceRuleEmoji)),
	say.As(lang.Name(tone.RuleBold), say.Just(locales.PlaceRuleBold)),
	say.As(lang.Name(tone.RuleDash), say.Just(locales.PlaceRuleDash)),
	say.As(lang.Name(tone.RuleReveal), say.Just(locales.PlaceRuleReveal)),
	say.As(lang.Name(tone.RulePile), say.Just(locales.PlaceRulePile)),
	say.As(lang.Name(tone.RuleChina), say.Just(locales.PlaceRuleChina)),
	say.As(lang.Name(tone.RuleMarks), say.Just(locales.PlaceRuleMarks)),
	say.As(lang.Name(tone.RuleTaiwan), say.Just(locales.PlaceRuleTaiwan)),
	say.As(lang.Name(tone.RuleTraditional), say.Just(locales.PlaceRuleTraditional)),
	say.As(lang.Name(tone.RuleMarksCN), say.Just(locales.PlaceRuleMarksCn)),
	say.As(lang.Name(tone.RuleOpen), say.Just(locales.PlaceRuleOpen)),
	say.As(lang.Name(tone.RuleClose), say.Just(locales.PlaceRuleClose)),
	say.As(lang.Name(tone.RuleBuddy), say.Just(locales.PlaceRuleBuddy)),
	say.As(lang.Name(tone.RuleBot), say.Just(locales.PlaceRuleBot)),
	say.As(lang.Name(tone.RuleGlue), say.Just(locales.PlaceRuleGlue)),
	say.As(lang.Name(tone.RuleSwap), say.Just(locales.PlaceRuleSwap)),
	say.As(lang.Name(tone.RuleStack), say.Just(locales.PlaceRuleStack)),
	say.As(lang.Name(tone.RuleHollow), say.Just(locales.PlaceRuleHollow)),
	say.As(lang.Name(tone.GapPhrase), say.Just(locales.QuizGapPhrase)),
	say.As(lang.Name(tone.GapOpener), say.Just(locales.QuizGapOpener)),
	say.As(lang.Name(tone.GapAI), say.Just(locales.QuizGapAiTone)),
	say.As("%d 位元組", func(v []string) string { return locales.PlaceBytes(v[0]) }),
)

// ruleList 是幾種 AI 味的名稱排成一串。
func ruleList(rules []string) string {
	out := make([]string, len(rules))
	for i, r := range rules {
		out[i] = say.Ours(lang.Name(r))
	}
	return strings.Join(out, locales.WriteListSep())
}

// placeName、placeAbout、placeHint 是代筆「要發在哪裡」的名稱、說明和例子。Threads 這些平台名不翻。
func placeName(p tone.Place) string {
	switch p.ID {
	case "blog":
		return locales.PlaceBlog()
	case tone.OtherPlace:
		return say.NameOf(p.Name)
	}
	return p.Name
}

func placeAbout(p tone.Place) string {
	switch p.ID {
	case "threads":
		return locales.PlaceThreadsAbout()
	case "ig":
		return locales.PlaceIgAbout()
	case "fb":
		return locales.PlaceFbAbout()
	case "blog":
		return locales.PlaceBlogAbout()
	case "medium":
		return locales.PlaceMediumAbout()
	case "readme":
		return locales.PlaceReadmeAbout()
	}
	return locales.PlaceOtherAbout()
}

func placeHint(p tone.Place) string {
	switch p.ID {
	case "threads":
		return locales.PlaceThreadsHint()
	case "ig":
		return locales.PlaceIgHint()
	case "fb":
		return locales.PlaceFbHint()
	case "blog":
		return locales.PlaceBlogHint()
	case "medium":
		return locales.PlaceMediumHint()
	case "readme":
		return locales.PlaceReadmeHint()
	}
	return locales.PlaceOtherHint()
}
