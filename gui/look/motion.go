package look

import (
	"time"

	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 動畫只做三件事：告訴你畫面從哪裡來、數字有多大、剛剛按的東西有反應。
// 換頁和對話框在 0.25 秒內結束，圖表在 1 秒內長完，不會擋著人做事。

const Ms = time.Millisecond

var (
	// 換頁：內容淡入，往上移一點點
	PageIn = s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 220 * Ms}, Opacity: true, Pose: true}), s.Enter(s.Opacity(0), s.Y(10)))
	// 對話框：從稍微小一點長出來，關掉時快一點
	Pop = s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * Ms}, ExitDuration: 120 * Ms, Opacity: true, Pose: true}),
		s.Enter(s.Opacity(0), s.Scale(0.96), s.Y(8)), s.Exit(s.Opacity(0), s.Scale(0.98)))
	// 出錯的那一條：推開下面的內容
	Unfold = s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * Ms}, Opacity: true, Size: true}),
		s.Enter(s.Opacity(0), s.Collapse(true)), s.Exit(s.Opacity(0), s.Collapse(true)))
	// 新訊息
	BubbleIn = s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 240 * Ms}, Opacity: true, Pose: true}), s.Enter(s.Opacity(0), s.Y(14)))
	// 重新排序的列會滑到新位置
	Glide = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 320 * Ms}, Position: true, Colors: true})
)

// SlideIn 是左右分頁：往右邊的分頁走，內容就從右邊進來。
func SlideIn(dir float32) s.Attr {
	return s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 240 * Ms}, Opacity: true, Pose: true}), s.Enter(s.Opacity(0), s.X(28*dir)))
}

// 這些是會滑過去的選取標記：分頁、左邊列表的底色、切換鈕（每一組各滑各的）。
type (
	tabPill struct{}
	NavPill struct{}
	segPill struct{ at *ui.Signal[int] }
)

// Under 放在選到的那一個上：滑過來的底色從其他項目的字底下經過，不會蓋住字。
func Under(on func() bool) s.Attr { return s.When(on, s.ZIndex(-1)) }

func Moves(what any) s.Attr {
	return ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 320 * Ms, Bounce: 0.12}}, Match: what})
}

// Grow 是圖表從 0 長到 1 的進度，等到真的捲到看得見才開始。
func Grow() *ui.Animated { return ui.NewAnimated(0, ui.Animation{Duration: 900 * Ms, Ease: ui.Linear}) }

func WhenSeen(el ui.Element, k *ui.Animated) ui.Element {
	ui.Watch(el.InView(ui.InViewOptions{Amount: 0.2}).Get, func(in, _ bool) {
		if in {
			k.Set(1)
		}
	})
	return el
}

// Part 是第 i 個（共 n 個）的進度：一個接一個開始，先快後慢。
func Part(k float32, i, n int) float32 {
	const spread = 0.45
	late := float32(0)
	if n > 1 {
		late = spread * float32(i) / float32(n-1)
	}
	return ui.EaseOut(min(max((k-late)/(1-spread), 0), 1))
}

// Rise 從底部長高，Reach 從左邊伸長。0 在這裡代表「原本大小」，所以最小給一點點。
func Rise(k *ui.Animated, i, n int) s.Attr {
	return ui.LivePose(func() s.Transform {
		return s.Transform{ScaleY: max(Part(k.Get(), i, n), 0.001), OriginY: s.Frac(1)}
	})
}

func Reach(k *ui.Animated, i, n int, from float32) s.Attr {
	return ui.LivePose(func() s.Transform {
		return s.Transform{ScaleX: max(Part(k.Get(), i, n), 0.001), OriginX: s.Frac(from)}
	})
}

func Appear(k *ui.Animated, i, n int) s.Attr {
	return ui.LiveOpacity(func() float32 { return Part(k.Get(), i, n) })
}

// Typing 是正在輸入的三個點。
func Typing() {
	t := ui.Loop(1100*Ms, ui.Linear)
	ui.Row().Label(locales.UiTyping()).Style(Bub, s.Height(38), s.Gap(5), s.Align(s.Center)).Children(func() {
		for i := range 3 {
			ui.Box().Style(s.Width(7), s.Height(7), s.Radius(3.5), s.Background(MeText), ui.LivePose(func() s.Transform {
				x := t.Get()*2 - float32(i)*0.22
				if x < 0 || x > 1 {
					return s.Transform{}
				}
				return s.Transform{Y: -16 * x * (1 - x)}
			}))
		}
	})
}
