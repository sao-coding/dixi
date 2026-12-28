package store_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/store"

	_ "modernc.org/sqlite"
)

// 舊資料庫裡存著 pic=Photo 但 more 寫著 video 的訊息，打開後會自動補成 Video，再匯入不重複、貼圖名稱也讀得出來。
func TestMediaUpgradeAndReimport(t *testing.T) {
	file := filepath.Join(t.TempDir(), "dixi.db")
	db, err := store.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	lib := &chat.Library{
		Convs: []*chat.Conv{
			{
				ID: "facebook:a", Source: "facebook", Title: "小花", People: []string{"小花", "我本人"},
				Msgs: []chat.Msg{
					{Who: "我本人", T: 1735689600000, Kind: chat.Text, Text: "早安"},
					{Who: "我本人", T: 1735689610000, Kind: chat.Media, Pic: chat.Photo, More: &chat.More{JSON: `{"parts":[{"name":"clip.mp4","type":"video"}]}`}},
					{Who: "我本人", T: 1735689620000, Kind: chat.Media, Pic: chat.Sticker, Sticker: "369239263222822", More: &chat.More{JSON: `{"parts":[{"name":"369239263222822.png","type":"sticker"}]}`}},
				},
			},
			{
				ID: "line:b", Source: chat.LineSource, Title: "阿明", Precision: chat.Minute, People: []string{"阿明", "我本人"},
				Msgs: []chat.Msg{
					{Who: "阿明", T: 1735689640000, Kind: chat.Text, Text: "在嗎"},
					{Who: "我本人", T: 1735689650000, Kind: chat.Text, Text: "在喔"},
					{Who: "阿明", T: 1735689660000, Kind: chat.Text, Text: "吃飯沒"},
					{Who: "我本人", T: 1735689700000, Kind: chat.Media, Pic: chat.Photo},
				},
			},
		},
		Names: &chat.Names{},
	}
	if _, err := db.Put(lib, nil); err != nil {
		t.Fatal(err)
	}
	db.Close()

	// 模擬舊版資料庫：把 video 那則改成 Photo、拿掉 media_pic 和 line_video 標記
	raw, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`UPDATE messages SET pic=? WHERE t=1735689610000`, chat.Photo); err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`DELETE FROM facts WHERE k IN ('media_pic', 'line_video')`); err != nil {
		t.Fatal(err)
	}
	raw.Close()

	db, err = store.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	got, err := db.Library(map[string]string{"facebook": "我本人", "line": "我本人"}, chat.Mute{})
	if err != nil {
		t.Fatal(err)
	}
	if !got.LineOld {
		t.Error("舊版 LINE 應該標記 LineOld")
	}
	if got.Convs[0].Msgs[1].Pic != chat.Video {
		t.Errorf("影片沒有從 more 補回來：%v", got.Convs[0].Msgs[1].Pic)
	}
	if got.Convs[0].Msgs[2].Sticker != "369239263222822" {
		t.Errorf("貼圖編號沒有讀出來：%q", got.Convs[0].Msgs[2].Sticker)
	}

	// 再匯入一次（含 LINE 變成 Video）：不能多出重複訊息，且 LineOld 消失
	lib.Convs[0].Msgs[1].Pic = chat.Video
	lib.Convs[1].Msgs[3].Pic = chat.Video
	rep, err := db.Put(lib, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Added != 0 {
		t.Errorf("再匯入不該新增訊息，Added=%d", rep.Added)
	}
	got2, err := db.Library(map[string]string{"facebook": "我本人", "line": "我本人"}, chat.Mute{})
	if err != nil {
		t.Fatal(err)
	}
	if got2.LineOld {
		t.Error("重新匯入 LINE 之後 LineOld 應該消失")
	}
	if got2.Convs[1].Msgs[3].Pic != chat.Video {
		t.Errorf("重新匯入 LINE 後沒有更新成 Video：%v", got2.Convs[1].Msgs[3].Pic)
	}
}
