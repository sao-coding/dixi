package people

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/gui/app"
	"dixi/gui/guitest"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
	"dixi/locales"

	"github.com/egoist/mygo/ui"
)

func TestMateLine(t *testing.T) {
	guitest.OnlyZh(t)
	at := func(f func(*tone.Person)) *tone.Person {
		p := tone.Person{Mine: 500, Theirs: 500, Len: 6, Burst: 30, Wait: 60, Start: 50, Mate: tone.Mate{TheirLen: 6, TheirBurst: 30, TheirWait: 60}}
		f(&p)
		return &p
	}
	for want, p := range map[string]*tone.Person{
		"你跟對方聊天的節奏差不多":            at(func(p *tone.Person) {}),
		"跟對方比，你打得比較短，也比較常一次連傳好幾則": at(func(p *tone.Person) { p.Len, p.Mate.TheirLen, p.Burst = 4, 12, 52 }),
		"跟對方比，你回得比較慢":             at(func(p *tone.Person) { p.Wait = 600 }),
		"跟對方比，你比較少先開口":            at(func(p *tone.Person) { p.Start = 20 }),
		"對方傳得太少，還比不出你們差在哪":        at(func(p *tone.Person) { p.Theirs = 5 }),
	} {
		if got := mateLine(p); got != want {
			t.Errorf("要說「%s」，卻是「%s」", want, got)
		}
	}
}

// 「你和 X」和對象表格：每個數字都要有單位和說明，算不準的不能寫成 0。
func TestMatePage(t *testing.T) {
	r, dir, _ := guitest.Ready(t)
	if err := tonetest.WriteDiscord(dir); err != nil {
		t.Fatal(err)
	}
	r.App.Analyze([]string{filepath.Join(dir, "discord")}, nil)
	r.Wait("加完", func() bool { return r.App.Busy.Peek() == "" })
	r.App.Analyze(nil, func() error { return r.App.Core.SetMe("discord", "小測（tester_01）") })
	r.Wait("算完", func() bool { return r.App.Busy.Peek() == "" })
	// 虛構對話每個人都差不多，換成差很多的數字，才看得出圖畫得對不對
	r.App.Edit(func(st *app.Saved) {
		res := *st.Result
		ps := slices.Clone(res.Stats.People)
		for i := range ps {
			p := &ps[i]
			f := float64(i)
			p.Mine, p.Theirs = 12345-700*i, 9000-500*i
			p.Len, p.Burst, p.Emoji = 4+f*0.7, math.Mod(52+f*17, 80), math.Mod(3+f*7, 40)
			if p.Room {
				continue
			}
			p.Wait, p.Start = 8+i*i*90, math.Mod(63+f*21, 100)
			p.Mate.Alike = math.Mod(71+f*13, 45) + 45
		}
		p := &ps[0]
		p.Media, p.System = 420, 35
		p.Mate.TheirLen, p.Mate.TheirBurst, p.Mate.TheirWait = 13.4, 9, 340
		p.Mate.Diffs = []tone.Rate{{ID: "punct.period", Name: "句號", Me: 1.2, Others: 38.5}, {ID: "laugh.haha", Name: "哈哈", Me: 21.6, Others: 6}, {ID: "emoji", Name: " emoji ", Me: 11, Others: 2.4}, {ID: "punct.space", Name: "空白斷句", Me: 9.1, Others: 1.8}, {ID: "end:欸", Name: "句尾「欸」", Me: 6.3, Others: 0.4}, {ID: "zhuyin", Name: "注音文", Me: 4, Others: 0}}
		p.Mate.Ours, p.Mate.Mine, p.Mate.Theirs = []string{"爬山團", "大杯的"}, []string{"累死", "超扯"}, []string{"主管又"}
		q := &ps[1]
		q.Theirs, q.Wait, q.Start, q.Mate = 7, -1, -1, tone.Mate{Alike: -1, TheirLen: 3, TheirWait: -1}
		res.Stats.People = ps
		st.Result = &res
	})
	r.App.Page.Set("tone")
	r.App.Tab.Set(4)
	r.Win.Advance(400 * time.Millisecond)
	zh := locales.In("zh-Hant")
	for _, c := range [][2]string{{zh.PeopleColMine(), zh.PeopleColMineWhat()}, {zh.PeopleColTheirs(), zh.PeopleColTheirsWhat()}, {zh.PeopleColLen(), zh.PeopleColLenWhat()}, {zh.PeopleColBurst(), zh.PeopleColBurstWhat()}, {"emoji", zh.PeopleColEmojiWhat()}, {zh.PeopleColWait(), zh.PeopleColWaitWhat()}, {zh.PeopleColAlike(), zh.PeopleColAlikeWhat()}} {
		r.Click("照「" + c[0] + "」排")
		r.See(c[1])
	}
	r.Shot("50-people")
	r.Click("照「多久回」排")
	r.Shot("51-people-wait")
	ps := r.App.State.Peek().Result.Stats.People
	open := func(id string) {
		r.App.OpenMate(id)
		r.Win.Advance(300 * time.Millisecond)
	}
	open(ps[0].ID)
	r.See("一共聊了 21,345 則文字（你 58%、對方 42%）", "你傳的", "12,345 則（58%）", "對方傳的", "9,000 則（42%）", "總共", "21,345 則", "另外略過 455 則（貼圖、照片、通話等媒體 420 則、系統通知或自動回覆 35 則），加上去一共 21,800 則。", "聊天的節奏", "100%", "每傳 100 則訊息，有幾則這樣打", "38.5 則", "跟對方比")
	r.Shot("52-mate")
	down := func() {
		r.Win.Scroll(ui.Point{X: 580, Y: 350}, 0, 5000)
		r.Win.Advance(300 * time.Millisecond)
	}
	down()
	r.See(fmt.Sprintf("%d 個人裡", len(ps)-3), "最不像你", "只有你們之間會講的")
	r.Shot("53-mate-more")
	r.Click("關閉")
	open(ps[1].ID)
	r.See("對方傳得太少")
	if r.Win.HasText("0 秒") || r.Win.HasText("誰先開口") {
		t.Errorf("不知道的卻寫出來了：%q", r.Win.Texts())
	}
	r.Shot("54-mate-few")
	r.Click("關閉")
	room := ps[slices.IndexFunc(ps, func(p tone.Person) bool { return p.Room })]
	open(room.ID)
	r.Wait("翻完紀錄", func() bool { return r.Win.HasText("這段時間每個人說了幾則文字") })
	r.See("你和貓王話一樣多，都是 200 則", "這段時間每個人說了幾則文字", "你最常在 #大廳 講話")
	if all := strings.Join(r.Win.Texts(), " "); strings.Contains(all, "誰先開口") || strings.Contains(all, "多久回訊息") {
		t.Error("伺服器不該有兩個人之間才有的項目")
	}
	r.Shot("55-mate-room")
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}
}
