package tone

import (
	"cmp"
	"slices"
	"sort"

	"dixi/internal/chat"
)

// MediaItem 是一種非文字訊息的數量與佔比。Rate 是每 100 則包含文字與媒體的訊息裡有幾則。
type MediaItem struct {
	Kind       chat.Pic `json:"kind"`
	Name       string   `json:"name"`
	Me         int      `json:"me"`
	MeRate     float64  `json:"meRate"`
	Others     int      `json:"others,omitempty"`
	OthersRate float64  `json:"othersRate"`
}

// MediaStats 是「說話習慣」或對象頁面用的非文字訊息統計。
type MediaStats struct {
	Me       int         `json:"me"`
	MeAll    int         `json:"meAll"`
	Others   int         `json:"others,omitempty"`
	TheirAll int         `json:"theirAll,omitempty"`
	Items    []MediaItem `json:"items,omitempty"`
	Stickers []Count     `json:"stickers,omitempty"`
}

// YearMedia 是一整年的非文字訊息統計（不含通話與系統訊息）。
type YearMedia struct {
	Total    int               `json:"total"`
	All      int               `json:"all"`
	By       [chat.NumPics]int `json:"by"`
	Stickers []Count           `json:"stickers,omitempty"`

	stickers map[string]int
}

var mediaOrder = []chat.Pic{chat.Photo, chat.Sticker, chat.Video, chat.Audio, chat.Gif, chat.Link, chat.File, chat.NoPic}

// PicName 是畫面上看的非文字種類名稱。
func PicName(p chat.Pic) string {
	switch p {
	case chat.Sticker:
		return "貼圖"
	case chat.Photo:
		return "照片"
	case chat.Video:
		return "影片"
	case chat.Gif:
		return "GIF"
	case chat.Audio:
		return "語音"
	case chat.Link:
		return "連結／貼文"
	case chat.Call:
		return "通話"
	case chat.File:
		return "檔案"
	default:
		return "其他"
	}
}

func topStickers(m map[string]int, limit int) []Count {
	if len(m) == 0 {
		return nil
	}
	out := make([]Count, 0, len(m))
	for k, n := range m {
		if n > 0 && k != "" {
			out = append(out, Count{Word: k, N: n})
		}
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].N != out[b].N {
			return out[a].N > out[b].N
		}
		return out[a].Word < out[b].Word
	})
	return out[:min(len(out), limit)]
}

func buildMediaStats(me *tally, others []*tally, stickers map[string]int) MediaStats {
	ms := MediaStats{MeAll: me.all, Stickers: topStickers(stickers, 8)}
	for _, k := range mediaOrder {
		n := me.media[k]
		ms.Me += n
		var oth float64
		for _, o := range others {
			oth += float64(o.media[k]) / float64(max(1, o.all)) * 100 / float64(len(others))
		}
		oth = round1(oth)
		rate := round1(float64(n) / float64(max(1, me.all)) * 100)
		if n > 0 || oth > 0 {
			ms.Items = append(ms.Items, MediaItem{Kind: k, Name: PicName(k), Me: n, MeRate: rate, OthersRate: oth})
		}
	}
	slices.SortStableFunc(ms.Items, func(a, b MediaItem) int {
		if c := cmp.Compare(b.Me, a.Me); c != 0 {
			return c
		}
		return cmp.Compare(b.OthersRate, a.OthersRate)
	})
	return ms
}

func buildPersonMedia(me, them *tally, onlyMe bool) MediaStats {
	ms := MediaStats{MeAll: me.all}
	if !onlyMe {
		ms.TheirAll = them.all
	}
	for _, k := range mediaOrder {
		a := me.media[k]
		b := 0
		if !onlyMe {
			b = them.media[k]
		}
		ms.Me += a
		ms.Others += b
		if a > 0 || b > 0 {
			ms.Items = append(ms.Items, MediaItem{
				Kind:       k,
				Name:       PicName(k),
				Me:         a,
				MeRate:     round1(float64(a) / float64(max(1, me.all)) * 100),
				Others:     b,
				OthersRate: round1(float64(b) / float64(max(1, them.all)) * 100),
			})
		}
	}
	slices.SortStableFunc(ms.Items, func(a, b MediaItem) int {
		return cmp.Compare(b.Me+b.Others, a.Me+a.Others)
	})
	return ms
}

func (y *YearMedia) add(m *chat.Msg) {
	if m.Kind != chat.Media || m.Pic == chat.Call {
		return
	}
	y.Total++
	k := m.Pic
	if int(k) >= chat.NumPics {
		k = chat.NoPic
	}
	y.By[k]++
	if k == chat.Sticker && m.Sticker != "" {
		if y.stickers == nil {
			y.stickers = map[string]int{}
		}
		y.stickers[m.Sticker]++
	}
}

func (y *YearMedia) finish(textMine int) {
	y.All = textMine + y.Total
	y.Stickers = topStickers(y.stickers, 6)
	y.stickers = nil
}

// MediaCounts 列出分析時因為非文字而被略過的對話組數（依種類由多到少）。
func (d Dropped) MediaCounts() []Count {
	var out []Count
	for i, n := range d.MediaBy {
		if n > 0 {
			out = append(out, Count{Word: PicName(chat.Pic(i)), N: n})
		}
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].N != out[b].N {
			return out[a].N > out[b].N
		}
		return out[a].Word < out[b].Word
	})
	return out
}
