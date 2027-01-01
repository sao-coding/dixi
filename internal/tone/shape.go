package tone

import (
	"math/rand/v2"

	"dixi/internal/chat"
)

const (
	// ShapeCharBins 是每輪字數分檔的格數：1-2、3-4、5-8、9-16、17-32、33+。
	ShapeCharBins = 6
	// ShapeLineBins 是一次發幾則的分檔格數：1、2、3、4+。
	ShapeLineBins = 4
	// MinShapeRel 是單一關係至少要幾輪才單獨使用自己的分布；少於這個數就退回整體，
	// 因為 6×4 共 24 格，樣本太少時大部分格子會是 0 或 1，抽出來不穩。
	MinShapeRel = 30
	// ShapeMaxChars33 是「33+」那一檔抽中時給 AI 的字數上限。
	// pairs.go 本來就會篩掉超過 120 字的回覆，33+ 涵蓋 33 到 120 字，多數長回覆仍遠低於 80 字；
	// 取 80 夠自然講完一兩句，又不會讓 AI 寫成一大段文章。
	ShapeMaxChars33 = 80
)

// ShapeCharCaps 是各字數檔的上緣，對應 1-2、3-4、5-8、9-16、17-32、33+。
var ShapeCharCaps = [ShapeCharBins]int{2, 4, 8, 16, 32, ShapeMaxChars33}

// ShapeCharLabels 是各字數檔的標示。
var ShapeCharLabels = [ShapeCharBins]string{"1-2", "3-4", "5-8", "9-16", "17-32", "33+"}

// ShapeLineLabels 是各則數檔的標示。
var ShapeLineLabels = [ShapeLineBins]string{"1", "2", "3", "4+"}

// ShapeGrid 是一張「字數檔 × 則數檔」的次數表。
type ShapeGrid struct {
	Total int                               `json:"total"`
	Cells [ShapeCharBins][ShapeLineBins]int `json:"cells"`
}

func (g *ShapeGrid) add(chars, lines int) {
	g.Cells[charBin(chars)][lineBin(lines)]++
	g.Total++
}

func (g ShapeGrid) total() int {
	sum := 0
	for ci := range ShapeCharBins {
		for li := range ShapeLineBins {
			sum += g.Cells[ci][li]
		}
	}
	return sum
}

// Shape 記錄整體和每種關係（chat.Friend、chat.Family、chat.Partner、chat.Work 等）的回覆形狀分布，
// 可直接序列化成 JSON（例如 data/shape.json）。
type Shape struct {
	Chars []string             `json:"chars"`
	Lines []string             `json:"lines"`
	All   ShapeGrid            `json:"all"`
	ByRel map[string]ShapeGrid `json:"byRel,omitempty"`
}

// Cap 是從形狀表抽出來的單次回覆上限（不設下限）。
type Cap struct {
	Lines int `json:"lines"`
	Chars int `json:"chars"`
}

func charBin(n int) int {
	switch {
	case n <= 2:
		return 0
	case n <= 4:
		return 1
	case n <= 8:
		return 2
	case n <= 16:
		return 3
	case n <= 32:
		return 4
	default:
		return 5
	}
}

func lineBin(n int) int {
	switch {
	case n <= 1:
		return 0
	case n == 2:
		return 1
	case n == 3:
		return 2
	default:
		return 3
	}
}

// ShapeOf 統計每一輪（Pair.Reply）的加總字數和則數分布，整體一份、各關係各一份。
// 沒有內容的回合略過；沒標關係的（Relation 為空）當成 chat.Friend；私密關係不放進 ByRel。
func ShapeOf(pairs []Pair) Shape {
	s := Shape{
		Chars: ShapeCharLabels[:],
		Lines: ShapeLineLabels[:],
	}
	for _, p := range pairs {
		if len(p.Reply) == 0 {
			continue
		}
		chars := 0
		for _, m := range p.Reply {
			chars += chat.RuneLen(m)
		}
		if chars == 0 {
			continue
		}
		s.All.add(chars, len(p.Reply))
		rel := p.Relation
		if rel == "" {
			rel = chat.Friend
		}
		if rel != chat.Private {
			if s.ByRel == nil {
				s.ByRel = map[string]ShapeGrid{}
			}
			g := s.ByRel[rel]
			g.add(chars, len(p.Reply))
			s.ByRel[rel] = g
		}
	}
	return s
}

// Draw 照分布替某種關係抽一張上限牌。該關係樣本少於 MinShapeRel 或沒有紀錄時退回整體；
// 整張表都是空的就回傳零值 Cap{}。
func (s Shape) Draw(rel string, r *rand.Rand) Cap {
	grid := s.All
	if rel != "" && rel != chat.Private {
		if g, ok := s.ByRel[rel]; ok && g.total() >= MinShapeRel {
			grid = g
		}
	}
	total := grid.total()
	if total <= 0 {
		return Cap{}
	}
	var k int
	if r != nil {
		k = r.IntN(total)
	} else {
		k = rand.IntN(total)
	}
	for ci := range ShapeCharBins {
		for li := range ShapeLineBins {
			if k -= grid.Cells[ci][li]; k < 0 {
				return Cap{Lines: li + 1, Chars: ShapeCharCaps[ci]}
			}
		}
	}
	return Cap{}
}
