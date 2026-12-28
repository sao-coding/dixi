package app

import (
	"maps"
	"slices"

	"dixi/internal/core"
	"dixi/internal/tone"

	"github.com/egoist/mygo/ui"
)

// ChangeYears 改每一年的算法，改完在背景重算。
func (a *App) ChangeYears(fn func(*core.Settings)) {
	a.Edit(func(s *Saved) { s.Fresh = true })
	a.Recount(func() error { return a.Core.SetSettings(fn) })
}

// Years 是「只看最近幾年」：2、5，或 AllYears 全部都要。
func (a *App) Years(n int) {
	var back []int
	if r := a.State.Peek().Result; r != nil && n == tone.AllYears {
		for _, y := range r.Years {
			if a.LevelOf(y) == tone.LevelNone {
				back = append(back, y.Year)
			}
		}
	}
	a.ChangeYears(func(s *core.Settings) {
		if n != tone.AllYears {
			s.Years, s.YearLevels = n, nil
			return
		}
		s.Years = 0
		m := maps.Clone(s.YearLevels)
		for _, y := range back {
			if m == nil {
				m = map[int]tone.Level{}
			}
			m[y] = tone.LevelLittle
		}
		s.YearLevels = m
	})
}

// LevelOf 是某一年現在的檔位：使用者改過的優先，重算完之前畫面就先照這個。
func (a *App) LevelOf(y tone.YearPart) tone.Level {
	if l, ok := a.Settings.Peek().YearLevels[y.Year]; ok {
		return l
	}
	return y.Level
}

// NoYears 是每一年都不採用，沒有東西可以學。
func (a *App) NoYears() bool {
	r := a.State.Peek().Result
	return r != nil && len(r.Years) > 0 && !slices.ContainsFunc(r.Years, func(y tone.YearPart) bool { return a.LevelOf(y) > tone.LevelNone })
}

// ShowYears 到總覽的「這一年算多少」。
func (a *App) ShowYears() {
	if a.Page.Peek() == "tone" && a.Tab.Peek() == 0 && a.Kind.Peek() == "" && a.YearsBox.Valid() {
		a.YearsBox.ScrollIntoView(ui.ScrollIntoViewOptions{})
		return
	}
	a.ToYears = true
	a.Kind.Set("")
	a.Tab.Set(0)
	a.Page.Set("tone")
}
