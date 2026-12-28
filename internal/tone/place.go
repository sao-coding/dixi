package tone

import "slices"

// Place 是文章要發在哪裡。每個地方該多正式、多長、能不能分節都不一樣。
type Place struct {
	ID, Name string
	About    string  // 給使用者看的一句話
	How      string  // 給 AI 的要求
	Hint     string  // 輸入框裡的例子
	Social   bool    // 貼文，不分節、不條列
	Heads    float64 // 每 1000 字最多幾個小標題
	List     float64 // 條列最多占幾成的行
	Bold     float64 // 每 1000 字最多幾處粗體
}

// OtherPlace 是沒有指定平台：訊息、公告、信件這些，格式照他說的。
const OtherPlace = "other"

// Places 照畫面上的順序。
var Places = []Place{
	{ID: "threads", Name: "Threads", About: "很口語，30 到 200 字，不分標題也不條列", Social: true,
		How:  "很口語，像在跟網友碎念。30 到 200 字，絕對不超過 500 字。想到什麼講什麼，可以斷行，不用交代背景，也不用收尾。不要標題、條列、粗體，hashtag 最多一個。",
		Hint: "想講什麼？例如：週末去爬山，結果走錯路"},
	{ID: "ig", Name: "IG", About: "口語，50 到 250 字，像在講照片背後的事", Social: true,
		How:  "口語，像在跟朋友講這張照片背後的事。50 到 250 字。不要標題、條列、粗體。hashtag 最多三個，他沒提就不要放。",
		Hint: "照片是什麼、那天發生什麼事？"},
	{ID: "fb", Name: "Facebook", About: "口語，100 到 500 字，把一件事講完整", Social: true,
		How:  "口語，像在跟認識的人交代一件事的始末。100 到 500 字。可以分段，段落長短不用一樣。不要標題、條列、粗體。",
		Hint: "想跟朋友說什麼事？"},
	{ID: "blog", Name: "部落格", About: "半口語，600 到 1500 字，小標題很少", Heads: 2, List: 0.25, Bold: 3,
		How:  "半口語，用「我」來講自己的經過和想法。600 到 1500 字；素材不多就寫短，不要灌水。能一路寫下去就不要分節，真的換話題才放小標題。沒搞懂的地方可以直接說沒搞懂。",
		Hint: "想寫什麼主題？把你記得的經過貼上來"},
	{ID: "medium", Name: "Medium", About: "半口語，800 到 1800 字，觀點要清楚", Heads: 2, List: 0.2, Bold: 3,
		How:  "半口語，講清楚自己的看法和怎麼得到這個看法。800 到 1800 字；素材不多就寫短，不要灌水。能一路寫下去就不要分節，真的換話題才放小標題。",
		Hint: "想寫什麼看法？你是怎麼想到的"},
	{ID: "readme", Name: "README", About: "冷靜直接，說清楚做什麼、怎麼用", Heads: 14, List: 0.6, Bold: 6,
		How:  "給第一次看到這個專案的人看。冷靜、直接、短：先用一句話講它解決什麼問題，再講怎麼裝、怎麼用、有什麼限制。可以有小標題和指令區塊。不要形容詞堆疊、不要行銷口氣、不要喊口號。聊天的語助詞幾乎不留，只留他用字簡單直接的習慣。沒給的指令和功能不要自己編。",
		Hint: "這個專案做什麼？可以加入檔案或貼網址"},
	{ID: OtherPlace, Name: "其他", About: "訊息、公告、信件，格式和長度照你說的", Heads: 4, List: 0.5, Bold: 6,
		How:  "他沒有指定要發在哪裡。格式、長度、正式程度照那種東西該有的樣子。",
		Hint: "要寫什麼？素材可以直接貼在這裡"},
}

// PlaceOf 找平台，認不得的當作其他。
func PlaceOf(id string) Place {
	if i := slices.IndexFunc(Places, func(p Place) bool { return p.ID == id }); i >= 0 {
		return Places[i]
	}
	return Places[len(Places)-1]
}
