package core

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

func TestMonthCache(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteYears(dir); err != nil {
		t.Fatal(err)
	}
	c, err := Open(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Import([]string{filepath.Join(dir, "facebook-years"), filepath.Join(dir, "instagram-years")}, nil); err != nil {
		t.Fatal(err)
	}
	s := &State{}

	get := func(hide map[string]bool, ym int, sc tone.ReviewScope) (*tone.MonthReview, []int) {
		t.Helper()
		r, yms, err := c.Month(context.Background(), s, hide, ym, sc)
		if err != nil {
			t.Fatal(err)
		}
		return r, yms
	}

	// ym == 0 選最近有話夠多的月份（2026-01 在 WriteYears 裡有 114 則 >= 30）
	a, yms := get(nil, 0, tone.ReviewScope{})
	if a == nil || a.Year != 2026 || a.Month != 1 || len(yms) == 0 {
		t.Fatalf("預設月份應為 2026-01：r=%+v yms=%v", a, yms)
	}
	a2, _ := get(nil, 202601, tone.ReviewScope{})
	if !reflect.DeepEqual(a2, a) {
		t.Error("存起來再拿出來不一樣")
	}

	// 切換到單一平台
	ig, igYMs := get(nil, 0, tone.ReviewScope{Source: "instagram"})
	if ig == nil || ig.ScopeKind != "source" || len(igYMs) == 0 {
		t.Fatalf("單一平台查詢失敗：%+v", ig)
	}
	// Instagram 只到 2025-09，問 2025-12 應回 nil 但帶回可用清單
	miss, missYMs := get(nil, 202512, tone.ReviewScope{Source: "instagram"})
	if miss != nil || len(missYMs) != len(igYMs) {
		t.Errorf("沒有資料的月份應回 nil 與清單：miss=%v len=%d", miss, len(missYMs))
	}

	// 標成私密或加屏蔽詞後應自動作廢重算
	top := a.People[0]
	b, _ := get(map[string]bool{top.ID: true}, 202601, tone.ReviewScope{})
	if b == nil || b.Mine != a.Mine-top.Mine {
		t.Errorf("剛標私密應立即扣掉：a=%d b=%v", a.Mine, b)
	}

	if err := c.Tag(top.ID, chat.Private); err != nil {
		t.Fatal(err)
	}
	d, _ := get(nil, 202601, tone.ReviewScope{})
	if d == nil || d.Mine != a.Mine-top.Mine {
		t.Errorf("資料庫標私密後應重算：a=%d d=%v", a.Mine, d)
	}
	_ = c.Tag(top.ID, "")

	scopes, err := c.ReviewScopes(context.Background(), s, nil)
	if err != nil || len(scopes) < 4 {
		t.Fatalf("ReviewScopes 失敗：err=%v len=%d", err, len(scopes))
	}

	// 帶範圍的年度回顧也能快取
	ys, yList, err := c.YearScoped(context.Background(), s, nil, 2025, tone.ReviewScope{Source: "instagram"})
	if err != nil || ys == nil || len(yList) == 0 || ys.ScopeKind != "source" {
		t.Fatalf("YearScoped 失敗：err=%v ys=%+v list=%v", err, ys, yList)
	}

	ctx, stop := context.WithCancel(context.Background())
	stop()
	if _, _, err := c.Month(ctx, s, nil, 202511, tone.ReviewScope{}); err == nil {
		t.Error("取消后不該繼續算")
	}
}
