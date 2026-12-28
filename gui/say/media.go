package say

import (
	"fmt"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/locales"
)

func StickerLabel(raw string) string {
	if raw == "" {
		return ""
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return raw
		}
	}
	return locales.MediaStickerNo(raw)
}

// mediaCode 是句子裡挑說法用的代號：張照片、個貼圖、則語音。
func mediaCode(k chat.Pic) string {
	switch k {
	case chat.Photo:
		return "photo"
	case chat.Sticker:
		return "sticker"
	case chat.Video:
		return "video"
	case chat.Audio:
		return "voice"
	}
	return "other"
}

// MediaCount 是「1,234 張照片」。
func MediaCount(k chat.Pic, n int) string {
	return locales.MediaCount(mediaCode(k), n, Commas(float64(n)))
}

// MediaConclusion 用一句白話說清楚你的非文字使用習慣。
func MediaConclusion(m tone.MediaStats) string {
	if m.Me == 0 || len(m.Items) == 0 {
		return locales.MediaNone()
	}
	top := m.Items[0]
	moreThan := top.OthersRate > 0 && top.MeRate >= top.OthersRate*1.25
	lessThan := top.OthersRate > 0 && top.MeRate <= top.OthersRate*0.65
	switch top.Kind {
	case chat.Sticker:
		if moreThan {
			return locales.MediaStickerMore(fmt.Sprintf("%.1f", top.MeRate/top.OthersRate))
		}
		if lessThan {
			return locales.MediaStickerLess()
		}
		return locales.MediaSticker()
	case chat.Photo:
		if moreThan {
			return locales.MediaPhotoMore()
		}
		return locales.MediaPhoto()
	case chat.Video:
		return locales.MediaVideo()
	case chat.Audio:
		if moreThan {
			return locales.MediaVoiceMore()
		}
		return locales.MediaVoice()
	case chat.Link:
		return locales.MediaLink()
	case chat.File:
		return locales.MediaFile()
	default:
		return locales.MediaOther(NameIn(top.Name))
	}
}
