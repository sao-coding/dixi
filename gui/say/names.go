package say

import (
	"regexp"
	"strings"
	"sync"

	"dixi/internal/chat"
	"dixi/internal/lang"
	"dixi/internal/tone"
	"dixi/locales"
)

// internal/ 送到畫面上的名稱都是中文：它們存在使用者的資料裡，也寫進給 AI 的提示，不能改，也拿來判斷。
// 這裡只在要寫到畫面上的那一刻換成介面的語言。拿來比較的一律用原本的名稱。

var Names = map[string]func() string{
	// 標點和寫法
	"句號": locales.NamePeriod, "逗號": locales.NameComma, "問號": locales.NameQuestion, "驚嘆號": locales.NameBang,
	"波浪號": locales.NameTilde, "刪節號": locales.NameEllipsis, "空白斷句": locales.NameSpaces,
	"注音文": locales.NameBopomofo, "夾英文": locales.NameEnglish, "句尾有啦、欸、喔這類": locales.NameParticles,
	"一則幾個字": locales.NameLength, "一次回幾則": locales.NameBurst, "一長串哈": locales.NameLongHa, "emoji": locales.PaceEmojiName,
	"10 字以內": locales.NameLen10, "11 到 20 字": locales.NameLen20, "超過 20 字": locales.NameLenMore,
	// 照片、貼圖這些
	"貼圖": locales.NameSticker, "照片": locales.NamePhoto, "影片": locales.NameVideo, "語音": locales.NameVoice,
	"語音訊息": locales.NameVoiceMsg, "連結／貼文": locales.NameLinkPost, "連結": locales.NameLink, "通話": locales.NameCall,
	"檔案": locales.NameFile, "圖片、貼圖或連結": locales.NamePicOrLink, "（圖片或貼圖）": locales.NamePicNote,
	"（圖片、貼圖或連結）": locales.NamePicLinkNote,
	// 平台和誰
	"官方資料包": locales.NamePackage, "Messenger 加密聊天": locales.NameSealed, "已刪除的帳號": locales.NameDeleted,
	"其他": locales.NameOther, "你": locales.NameYou, "一對一": locales.NameSolo, "群組": locales.NameGroup, "頻道": locales.NameChannel,
	"Discord 伺服器": locales.NameServer, "整個平台": locales.NameWholeApp, "個對話": locales.NameUnitChats, "個頻道": locales.NameUnitChannels,
}

// NameOf 是一個資料名稱在畫面上的說法。沒登記的（貼圖名稱、「哈哈」「XD」「hhh」）照原樣。
func NameOf(name string) string {
	n := strings.TrimSpace(name)
	if w, ok := strings.CutPrefix(n, "句尾「"); ok {
		w = strings.TrimSuffix(w, "」")
		if Lang() == lang.ZhHans { // 資料鍵是繁體字，簡體介面顯示成簡體那一包實際比的字
			for _, f := range lang.Get(lang.ZhHans).Features {
				if f.Name == n && f.End != "" {
					w = f.End
				}
			}
		}
		return locales.NameEnding(w)
	}
	if f := Names[n]; f != nil {
		return f()
	}
	return n
}

// NameIn 是放在句子中間的說法。英文的名稱開頭大寫，放進句子要變小寫；GIF、English 這種不變。
func NameIn(name string) string {
	n := NameOf(name)
	if !English() || len(n) < 2 || n[0] < 'A' || n[0] > 'Z' || n[1] < 'a' || n[1] > 'z' {
		return n
	}
	if first, _, _ := strings.Cut(n, " "); first == "English" || first == "Discord" || first == "Messenger" || first == "Bopomofo" {
		return n
	}
	return strings.ToLower(n[:1]) + n[1:]
}

func PicName(p chat.Pic) string { return NameOf(tone.PicName(p)) }

// RelationName 是關係標籤，RelationWho 是放在「跟…聊天」這種句子裡的說法。
func RelationName(r string) string {
	switch r {
	case chat.Friend:
		return locales.NameFriend()
	case chat.Family:
		return locales.NameFamily()
	case chat.Partner:
		return locales.NamePartner()
	case chat.Work:
		return locales.NameWork()
	case chat.Private:
		return locales.NamePrivate()
	}
	return ""
}

func RelationWho(r string) string {
	switch r {
	case chat.Friend:
		return locales.NameWithFriend()
	case chat.Family:
		return locales.NameWithFamily()
	case chat.Partner:
		return locales.NameWithPartner()
	case chat.Work:
		return locales.NameWithWork()
	}
	return RelationName(r)
}

// ---------- 整句的 ----------

// heard 是 internal/ 會說的一句話。zh 是原本的寫法，跟程式裡的一模一樣，%s、%d、%.0f 這些代表會變的部分；
// say 拿到那幾段字，說成介面的語言。
type heard struct {
	zh  string
	say func(v []string) string
}

// said 是全部的對照。每一組在自己的檔案裡用 Hear 加，不用改這裡。
var said []heard

// Hear 登記句子。後來登記的放前面先比：這個套件的說法比較籠統，每一頁自己的要優先。同一次裡面照寫的順序。
func Hear(xs ...heard) bool { said = append(xs, said...); return true }

// As 是一句的對照，給別的套件寫 Hear 用。
func As(zh string, f func(v []string) string) heard { return heard{zh, f} }

// Just 給沒有會變的部分的句子用。
func Just(f func() string) func([]string) string { return func([]string) string { return f() } }

var verb = regexp.MustCompile(`%(?:\.\d+)?[a-z]`)

var SaidRE = sync.OnceValue(func() []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(said))
	for i, x := range said {
		parts := verb.Split(x.zh, -1)
		for j := range parts {
			parts[j] = regexp.QuoteMeta(strings.ReplaceAll(parts[j], "%%", "%"))
		}
		out[i] = regexp.MustCompile(`(?s)^` + strings.Join(parts, `(.*?)`) + `$`)
	}
	return out
})

// Ours 把 internal/ 說的一句話換成介面的語言。不認得的照原樣，至少看得到原本的說法。
func Ours(text string) string {
	if Lang() == "zh-Hant" || text == "" {
		return text
	}
	for i, re := range SaidRE() {
		if m := re.FindStringSubmatch(text); m != nil {
			return said[i].say(m[1:])
		}
	}
	return text
}

// KindCode 是「只看朋友」「只看群組」這些篩選的代號，給句子挑說法用。空的是全部。
func KindCode(kind string) string {
	switch kind {
	case "":
		return "all"
	case tone.Solo:
		return "solo"
	case tone.Rooms:
		return "rooms"
	}
	return kind
}
