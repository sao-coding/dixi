package people

import (
	"cmp"
	"dixi/locales"
	"math"
	"slices"
	"strings"
	"time"

	"dixi/gui/app"
	"dixi/gui/cards"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/parts"
	"dixi/gui/say"
	"dixi/internal/tone"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- Discord 伺服器：左邊是頻道，右邊是選到的那個頻道 ----------

// servers 是現在看得到的伺服器，你說最多的在前面。
func servers(r *tone.Result) (out []tone.Person) {
	if r != nil {
		for _, p := range r.Stats.People {
			if say.HasChannels(&p) {
				out = append(out, p)
			}
		}
	}
	return out
}

// ---------- 頻道的樣子 ----------

// chanRow 是清單上的一列。lone 是討論串所在的頻道沒有匯出，只留名稱。
type chanRow struct {
	tone.Channel
	under, lone bool
}

type shelf struct {
	name string // 分類，空的是沒有分類
	rows []chanRow
}

// shelves 照 Discord 的分類排好，討論串放在所在的頻道下面。匯出檔沒有記原本的順序，所以你說最多的在前面。
func shelves(cs []tone.Channel) []shelf {
	thread := func(c *tone.Channel) bool { return say.ChanKind(c.Type) == "討論串" && c.Folder != "" }
	type root struct {
		chanRow
		kids      []chanRow
		mine, all int
	}
	var roots []*root
	for _, c := range cs {
		if !thread(&c) {
			roots = append(roots, &root{chanRow: chanRow{Channel: c}, mine: c.Mine, all: c.All})
		}
	}
	for _, c := range cs {
		if !thread(&c) {
			continue
		}
		var in *root
		for _, r := range roots { // 同名的可能不只一個，語音頻道開不了討論串，其他的選話多的
			talk := say.ChanKind(r.Type) != "語音" && say.ChanKind(r.Type) != "舞台"
			if r.Name == c.Folder && talk && (in == nil || r.All > in.All) {
				in = r
			}
		}
		if in == nil {
			in = &root{chanRow: chanRow{Channel: tone.Channel{ID: "?" + c.Folder, Name: c.Folder, Folder: locales.ServerLostParent()}, lone: true}}
			roots = append(roots, in)
		}
		in.kids = append(in.kids, chanRow{Channel: c, under: true})
		in.mine, in.all = in.mine+c.Mine, in.all+c.All
	}
	more := func(m, n, m2, n2 int) int { return cmp.Or(cmp.Compare(m2, m), cmp.Compare(n2, n)) }
	slices.SortStableFunc(roots, func(a, b *root) int { return more(a.mine, a.all, b.mine, b.all) })
	type sum struct{ mine, all, last int }
	var out []shelf
	sums := map[string]*sum{}
	for _, r := range roots {
		i := slices.IndexFunc(out, func(x shelf) bool { return x.name == r.Folder })
		if i < 0 {
			i = len(out)
			out = append(out, shelf{name: r.Folder})
			sums[r.Folder] = &sum{}
		}
		slices.SortStableFunc(r.kids, func(a, b chanRow) int { return more(a.Mine, a.All, b.Mine, b.All) })
		out[i].rows = append(append(out[i].rows, r.chanRow), r.kids...)
		x := sums[r.Folder]
		if x.mine, x.all = x.mine+r.mine, x.all+r.all; r.lone {
			x.last = 1
		}
	}
	slices.SortStableFunc(out, func(a, b shelf) int { // 沒有分類的在最上面，跟 Discord 一樣
		x, y := sums[a.name], sums[b.name]
		if (a.name == "") != (b.name == "") {
			return map[bool]int{true: -1, false: 1}[a.name == ""]
		}
		return cmp.Or(cmp.Compare(x.last, y.last), more(x.mine, x.all, y.mine, y.all))
	})
	return out
}

// isOff 是這個頻道現在算不算，剛按的也馬上算數。
func isOff(a *app.App, c *tone.Channel) bool {
	if off, ok := a.Server.Off.Get()[c.ID]; ok {
		return off
	}
	return c.Off
}

// ---------- 「對象」裡的伺服器 ----------

const fewRows = 5

// serversTab 是每個伺服器，和你最常講話的幾個頻道。
func serversTab(a *app.App) {
	ui.DynamicOn(func() *tone.Result { return a.State.Get().Result }, func(r *tone.Result) {
		ui.Column().Style(s.Gap(40)).Children(func() {
			for _, p := range servers(r) {
				ui.Column().Children(func() {
					ui.Row().Style(s.Gap(14), s.Align(s.Center), s.Padding(0, 0, 12, 0)).Children(func() {
						look.Avatar(true, p.ID, p.Name, 44)
						ui.Column().Style(look.Rest, s.Gap(1)).Children(func() {
							ui.Text(p.Name).Style(look.H1, look.One)
							ui.Text(locales.UiJoin(locales.ServerChannels(len(p.Channels)), saidHere(p.Mine, p.Mine+p.Theirs, p.Alone))).Style(look.Muted, s.FontSize(13), look.One)
						})
						look.Act(solidGray, locales.ServerSeeAll(), "").Label(locales.ServerSeeAllOf(p.Name)).OnClick(func() { a.OpenServer(p.ID, "") })
					})
					cs := spoken(p.Channels)
					if len(cs) == 0 {
						look.Para(locales.ServerAllOff()).Style(look.Muted)
						return
					}
					what := locales.ServerTopTalk()
					if p.OnlyMe() {
						what = locales.ServerTopMine()
					}
					ui.Text(what).Style(look.Muted, s.FontSize(13), s.LineHeight(1.5), s.Margin(0, 0, 8, 0))
					channelBars(a, cs[:min(len(cs), fewRows)], func(c tone.Channel) { a.OpenServer(p.ID, c.ID) }, nil)
				})
			}
		})
	})
	olderPeople(a)
}

// solidGray 是要人一眼看到、但不是在說你的按鈕，所以不用橘色。
var solidGray = s.Of(look.Btn, s.Background(s.Palette.Text), s.TextColor(s.Palette.Background), s.Hover(s.Opacity(0.86)))

// spoken 是有算進來、你也說過話的頻道，說最多的在前面。
func spoken(cs []tone.Channel) []tone.Channel {
	out := slices.DeleteFunc(slices.Clone(cs), func(c tone.Channel) bool { return c.Off || c.Mine == 0 })
	slices.SortStableFunc(out, func(a, b tone.Channel) int { return cmp.Compare(b.Mine, a.Mine) })
	return out
}

// channelBars 是你在每個頻道說了幾則，點了就打開那個頻道。open 不給就全部列出來。
func channelBars(a *app.App, cs []tone.Channel, pick func(tone.Channel), open *ui.Signal[bool]) {
	top, ticks := charts.Scale(float64(cs[0].Mine), math.Inf(1))
	k := look.Grow()
	end := s.Of(s.Width(16), s.NoShrink(true))
	names := s.Of(s.Width(charts.MateLeft+20), s.NoShrink(true))
	if say.English() { // 「Voice channel, 分類, 80 messages total」比中文長很多
		names = s.Of(s.Width(charts.MateLeft+60), s.NoShrink(true))
	}
	row := func(c tone.Channel) {
		all := locales.CardAllMsgs(say.MsgsRound(c.All))
		if c.OnlyMe() {
			all = locales.CardOnlyYou()
		} else if c.Alone > 0 {
			all = locales.ServerPartOnly()
		}
		if w := say.ChanWhere(&c); w != "" {
			all = locales.UiJoin(w, all)
		}
		ui.Row().Role(ui.RoleButton).Focusable().Label(locales.ServerOpen(say.ChanName(&c), say.MsgsRound(c.Mine))).OnClick(func() { pick(c) }).
			Style(s.Gap(16), s.Align(s.Center), s.Padding(8, 8), s.Margin(0, -8), s.Radius(8), s.Hover(s.Background(look.Hover)), look.Press).Children(func() {
			ui.Row().Style(names, s.Gap(10), s.Align(s.Center)).Children(func() {
				look.Icon(say.ChanIcon(c.Type), 16).Style(look.Muted)
				ui.Column().Style(look.Rest, s.Gap(1)).Children(func() {
					ui.Text(c.Name).TooltipTruncated().Style(s.FontWeight(s.Medium), look.One)
					ui.Text(all).Style(look.Muted, look.Tiny, look.One)
				})
			})
			ui.Column().Style(look.Rest).Children(func() {
				charts.Lane(true, parts.BarMsgs(float64(c.Mine)), func() { charts.Strip(k, float64(c.Mine), top, look.Me) })
			})
			look.Icon("chevron-right", 16).Style(look.Muted, end)
		})
	}
	look.WhenSeen(ui.Column().Children(func() {
		if open == nil {
			for _, c := range cs {
				row(c)
			}
		} else {
			ui.DynamicOn(open.Get, func(on bool) {
				for i, c := range cs {
					if i < fewChannels || on {
						row(c)
					}
				}
			})
		}
		ui.Row().Style(s.Gap(16)).Children(func() {
			ui.Box().Style(names)
			ui.Column().Style(look.Rest).Children(func() { charts.Ruler(ticks, locales.UnitMsgsAxis()) })
			ui.Box().Style(end)
		})
	}), k)
	if open != nil && len(cs) > fewChannels {
		look.More(open, locales.ServerSeeMine(len(cs)))
	}
}

// ---------- 伺服器那一頁 ----------

const (
	listWide  = 248
	serverMin = 1180 // 三欄都放得下的寬度。再窄就先收起最左邊那欄，右邊的圖才不會擠
)

// SidebarOn 是要不要顯示最左邊那欄。
func SidebarOn(a *app.App) bool {
	return a.Page.Get() != "server" || a.C.Size().Get().Width >= serverMin
}

func ServerPage(a *app.App) {
	g := a.Server
	now := func() *tone.Person { return app.ServerOf(a.State.Get().Result, g.ID.Get()) }
	leave := func() { a.Page.Set("tone"); a.Tab.Set(4) }
	a.C.Post(func() {
		if now() == nil {
			leave()
			return
		}
		if !a.Calc.Peek() {
			g.Off.Set(map[string]bool{})
		}
		a.LoadSpot()
	})
	ui.OnCleanup(func() { g.Run++; g.Slow.Set(false) })
	ui.Watch(func() *tone.Result { return a.State.Get().Result }, func(r, _ *tone.Result) {
		if app.ServerOf(r, g.ID.Peek()) == nil { // 整個不算，或刪掉了
			leave()
			return
		}
		a.LoadSpot()
	})
	ui.Watch(a.Calc.Get, func(on, _ bool) {
		if !on {
			a.Settled()
		}
	})
	ui.Row().Style(look.Rest, s.Width(s.Fill), s.Align(s.Stretch)).Children(func() {
		ui.Column().Style(s.Width(listWide), s.NoShrink(true), s.Height(s.Fill)).Children(func() {
			// 兩欄清單都在底色上，中間一條上下留空的細線。側邊欄收起來時線也不見
			ui.Show(func() bool { return SidebarOn(a) }, func() {
				ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(14), s.Bottom(14), s.Width(1), s.Background(look.Edge))
			})
			a.Head(false, func() {
				look.Tool(locales.ServerBack(), "arrow-left").Style(s.Margin(0, -4, 0, -12)).OnClick(leave)
				ui.DynamicOn(now, func(p *tone.Person) { serverPick(a, p) })
			})
			ui.DynamicOn(now, func(p *tone.Person) {
				if p != nil {
					channelList(a, p)
				}
			})
		})
		ui.Column().Style(look.Rest, s.Height(s.Fill)).Children(func() {
			type at struct {
				p  *tone.Person
				ch string
			}
			a.Head(true, func() {
				ui.DynamicOn(func() at { return at{now(), g.Ch.Get()} }, func(x at) {
					if x.p == nil {
						return
					}
					if i := slices.IndexFunc(x.p.Channels, func(c tone.Channel) bool { return c.ID == x.ch }); i >= 0 {
						channelHead(a, x.p, x.p.Channels[i])
						return
					}
					serverHead(a, x.p)
				})
			})
			a.Sheet(true, func() {
				ui.DynamicOn(g.Got.Get, func(x *app.ServerSpot) {
					if x == nil {
						ui.Column().Style(look.Rest, s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Show(g.Slow.Get, func() { ui.Text(locales.ServerReading()).Style(look.Muted) })
						})
						return
					}
					ui.ScrollView().TrackScroll(g.Body).Style(look.Rest, look.PageIn).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.MaxWidth(820), s.AlignSelf(s.Center), s.Padding(24, 22, 44, 22), s.Gap(36)).Children(func() {
							switch {
							case x.Err != "":
								look.Para(x.Err).Style(look.Muted)
							case x.Channel.ID == "":
								serverBody(a, x)
							case x.Spot != nil:
								channelBody(a, x)
							}
						})
					})
				})
			})
		})
	})
}

// serverPick 是現在看哪個伺服器。有好幾個就可以換。
func serverPick(a *app.App, p *tone.Person) {
	if p == nil {
		return
	}
	all := servers(a.State.Peek().Result)
	name := func() {
		look.Avatar(true, p.ID, p.Name, 26)
		ui.Text(p.Name).TooltipTruncated().Style(look.Rest, look.One, look.H2)
	}
	attr := s.Of(look.Rest, s.Direction(s.Horizontal), s.Gap(9), s.Align(s.Center), s.Height(38), s.Padding(0, 6), s.Radius(8))
	if len(all) < 2 {
		ui.Row().Style(attr).Children(name)
		return
	}
	ui.ButtonBase().Label(locales.ServerSwitch(p.Name)).Style(attr, s.Hover(s.Background(look.Hover)), look.Press).Children(func() {
		name()
		look.Icon("chevron-down", 15).Style(look.Muted)
	}).PopoverMenuButton(func(m *ui.Menu) {
		for _, x := range all {
			m.Item(x.Name).Checked(x.ID == p.ID).OnClick(func() { a.OpenServer(x.ID, "") })
		}
	})
}

// channelList 是左邊的頻道清單。
func channelList(a *app.App, p *tone.Person) {
	g := a.Server
	// 平常也要寫明文字顏色：只有選到時才寫的話，換頻道時會從透明開始變色，字閃一下
	edge := s.Of(s.TextColor(s.Palette.Text), s.Width(s.Fill), s.NoShrink(true), s.Gap(8), s.Align(s.Center), s.Radius(7), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Hover(s.Background(look.Hover)), look.Press)
	on := func(id string) func() bool { return func() bool { return g.Ch.Get() == id } }
	picked := func(id string) s.Attr {
		return s.When(on(id), s.Of(s.Background(look.Pick), s.BorderColor(look.Edge), s.Hover(s.Background(look.Pick)), s.TextColor(s.Palette.Text), look.Bold))
	}
	count := s.Of(look.Tiny, look.Muted, s.FontFeatures("tnum"), s.NoShrink(true), s.NoWrap(true))
	ui.ScrollView().TrackScroll(g.List).Style(look.Rest).Label(locales.ServerChannelList()).Children(func() {
		ui.Column().Style(s.Padding(10, 10, 24, 10), s.Gap(1)).Children(func() {
			ui.Row().Role(ui.RoleButton).Focusable().Label(locales.FindWholeServer()).OnClick(func() { a.ToChannel("") }).Style(edge, s.Height(36), s.Padding(0, 8), picked("")).Children(func() {
				look.Icon("stats", 16)
				ui.Text(locales.FindWholeServer()).Style(look.Rest, look.One)
			})
			ui.Row().Style(s.Padding(10, 9, 0, 9), s.Align(s.Center), look.Muted, look.Tiny).Children(func() {
				ui.Text(locales.ServerChannels(len(p.Channels))).Style(look.Rest)
				ui.Text(locales.ServerYouSaid())
			})
			for _, f := range shelves(p.Channels) {
				if f.name != "" {
					ui.Text(f.name).TooltipTruncated().Style(look.Muted, look.Tiny, look.Bold, look.One, s.Padding(14, 9, 4, 9), s.NoShrink(true))
				} else {
					ui.Box().Style(s.Height(4), s.NoShrink(true))
				}
				for _, c := range f.rows {
					pad := s.Of(s.Height(32), s.Padding(0, 9))
					if c.under {
						pad = s.Of(s.Height(30), s.Padding(0, 9, 0, 28), s.FontSize(13))
					}
					if c.lone { // 只是告訴你下面的討論串在哪裡，沒有東西可以打開
						ui.Row().Style(pad, s.Gap(8), s.Align(s.Center), s.NoShrink(true), look.Muted, s.Opacity(0.7)).Children(func() {
							look.Icon("hash", 15)
							ui.Text(c.Name).TooltipTruncated().Style(look.Rest, look.One)
						})
						continue
					}
					off := func() bool { return isOff(a, &c.Channel) }
					tell := func() string {
						t := say.ChanName(&c.Channel)
						if k := say.ChanKind(c.Type); k != "" {
							t = say.Ours(k) + " " + t
						}
						switch {
						case off():
							return locales.ServerTellOff(t)
						case c.Mine == 0:
							return locales.ServerTellQuiet(t)
						}
						return locales.ServerTellSaid(t, say.MsgsRound(c.Mine))
					}
					row := ui.Row().Group().Role(ui.RoleButton).Focusable().Label(tell).OnClick(func() { a.ToChannel(c.ID) }).
						Style(edge, pad, s.When(c.Mine == 0, look.Muted), s.When(off, look.Muted), picked(c.ID))
					row.ContextMenu(func(m *ui.Menu) {
						if c.All > 0 {
							m.Item(locales.ServerSeeChat()).OnClick(func() { readChannel(a, p, c.Channel) })
						}
						m.Item(map[bool]string{true: locales.ServerCount(), false: locales.ServerDontCount()}[off()]).OnClick(func() { a.CountChannel(c.Channel, off()) })
					})
					row.Children(func() {
						look.Icon(say.ChanIcon(c.Type), 15).Style(look.Muted)
						ui.Text(c.Name).TooltipTruncated().Style(look.Rest, look.One, s.When(off, s.Strikethrough(true)))
						ui.Box().Style(s.Height(24), s.MinWidth(24), s.NoShrink(true), s.Align(s.End), s.Justify(s.Center)).Children(func() {
							ui.Text(func() string {
								if off() {
									return locales.ServerOff()
								}
								return say.Commas(float64(c.Mine))
							}).Style(count, s.GroupHover(s.Opacity(0)), s.GroupFocusWithin(s.Opacity(0)))
							// 滑過去時，則數的位置換成開關
							ui.Box().Style(s.Position(s.Absolute), s.Right(-3), s.Top(0), s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1))).Children(func() {
								ui.DynamicOn(off, func(is bool) {
									label, ic := locales.ServerDontCount(), "ban"
									if is {
										label, ic = locales.ServerCount(), "undo-2"
									}
									ui.ButtonBase().Label(locales.ServerColon(label, c.Name)).Tooltip(label).Style(look.Ghost, s.Width(24), s.Height(24), s.Padding(0), s.Radius(6), s.Hover(s.Background(look.OnC), s.TextColor(s.Palette.Text))).
										OnClick(func() { a.CountChannel(c.Channel, is) }).Children(func() { look.Icon(ic, 14) })
								})
							})
						})
					})
				}
			}
		})
	})
}

// readChannel 打開這個頻道的完整對話。在哪裡找也一起換好，接著打字就只找這個頻道。
func readChannel(a *app.App, p *tone.Person, c tone.Channel) {
	lookIn(a, app.FindPlace{Kind: tone.InServer, ID: c.ID, Name: p.Name + " " + say.ChanName(&c)})
}

// lookIn 到找訊息那一頁，只看一段對話或整個伺服器。
func lookIn(a *app.App, w app.FindPlace) {
	a.OpenIn(w.ID, 0, "", w)
}

func serverHead(a *app.App, p *tone.Person) {
	look.Icon("stats", 18).Style(look.Muted)
	look.Heading(locales.FindWholeServer(), func() string {
		if a.Calc.Get() {
			return locales.ServerRecalc()
		}
		t := saidHere(p.Mine, p.Mine+p.Theirs, p.Alone)
		if p.OnlyMe() {
			return t
		}
		return locales.UiJoin(locales.ServerSpeakers(p.Speakers), t)
	})
	look.Act(look.Small(look.Plain), locales.ServerFind(), "search").Label(locales.ServerFindIn()).OnClick(func() { lookIn(a, app.FindPlace{Kind: tone.InServer, ID: p.ID, Name: p.Name}) })
	if w := a.PersonOf(p.ID); w != nil && a.State.Peek().Target == "" {
		relation(a, p.ID).Style(s.Width(104), s.Height(30), s.FontSize(13))
		look.Tool(locales.ServerMore(), "ellipsis").PopoverMenuButton(func(m *ui.Menu) {
			if slices.ContainsFunc(app.PeopleOf(a.State.Peek()), func(x app.Person) bool { return x.ID == w.ID }) {
				m.Item(locales.ServerSeeAI()).OnClick(func() { a.Open(w.ID) })
			}
			m.Item(locales.ServerExport()).OnClick(func() { a.OpenShare(w) })
			m.Item(locales.ServerMuteAll()).OnClick(func() { drop(a, *w) })
			m.Separator()
			m.Item(locales.ServerForget()).Danger().OnClick(func() { a.Forget(*w) })
		}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}})
	}
}

func channelHead(a *app.App, p *tone.Person, c tone.Channel) {
	look.Icon(say.ChanIcon(c.Type), 18).Style(look.Muted)
	look.Heading(c.Name, func() string {
		if a.Calc.Get() {
			return locales.ServerRecalc()
		}
		t := saidHere(c.Mine, c.All, c.Alone)
		if w := say.ChanWhere(&c); w != "" {
			t = locales.UiJoin(w, t)
		}
		return t
	})
	on := ui.NewSignal(!c.Off)
	ui.Watch(func() bool { return isOff(a, &c) }, func(off, _ bool) { on.Set(!off) })
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true), s.Margin(0, 6, 0, 0)).Tooltip(locales.ServerOffTip()).Children(func() {
		ui.Text(locales.ServerCount()).Style(s.FontSize(13), look.Muted)
		ui.Switch(on, "").Label(locales.ServerCountSwitch(c.Name)).OnChange(func() { a.CountChannel(c, on.Peek()) })
	})
	ui.Show(func() bool { x := a.Server.Got.Get(); return x != nil && x.Spot != nil && x.Msgs > 0 }, func() {
		look.Act(look.Small(look.Plain), locales.ServerSeeChat(), "").Label(locales.ServerSeeFull(c.Name)).OnClick(func() { readChannel(a, p, c) })
	})
}

// ---------- 整個伺服器 ----------

func serverBody(a *app.App, x *app.ServerSpot) {
	p := x.Server
	var usual tone.Usual
	if r := a.State.Peek().Result.Rel[tone.Solo]; r != nil {
		usual = r.Stats.Usual
	}
	ui.Row().Style(s.Gap(16), s.Align(s.Start)).Children(func() {
		ui.Text(roomLine(p, usual, usualSelf)).Style(look.Rest, look.H1, s.LineHeight(1.4))
		if x.Spot != nil && p.Mine > 0 {
			look.Act(look.Small(look.Plain), locales.CardShare(), "").Style(s.Margin(2, 0, 0, 0)).Tooltip(locales.ServerShareTip()).OnClick(func() { cards.ShootRoom(a, p, nil) })
		}
	})
	aloneHere(a, p)
	olderLine(a, p.Older)
	if cs := spoken(p.Channels); len(cs) > 0 {
		ui.Column().Children(func() {
			title := locales.CardOnlyIn(say.ChanName(&cs[0]))
			if len(cs) > 1 {
				title = locales.CardMostIn(say.Brief(say.ChanName(&cs[0])), strings.TrimSuffix(say.ShareText(float64(cs[0].Mine)/float64(max(1, p.Mine))*100), "%"))
			}
			sub := locales.ServerWhere()
			quiet, off := 0, 0
			for _, c := range p.Channels {
				if c.Off {
					off++
				} else if c.Mine == 0 {
					quiet++
				}
			}
			if quiet > 0 {
				sub = locales.UiJoin(sub, locales.ServerQuiet(quiet))
			}
			if off > 0 {
				sub = locales.UiJoin(sub, locales.ServerClosed(off))
			}
			charts.Section(title, sub)
			if slices.ContainsFunc(cs, func(c tone.Channel) bool { return c.Lost }) {
				look.Para(locales.ServerLostNames()).Style(look.Muted, s.FontSize(13), s.Margin(0, 0, 10, 0))
			}
			channelBars(a, cs, func(c tone.Channel) { a.ToChannel(c.ID) }, ui.NewSignal(false))
		})
	}
	if x.Spot == nil {
		return
	}
	if p.Speakers > 1 {
		ui.Column().Children(func() { talkers(p) })
	}
	spotMonths(a, x)
	rankings(a, x.Ranks, "server")
	parts.RoomDiffs(p, usual, parts.Solo, 0)
	mateHours(a, p)
	mateWords(a, []wordSet{{locales.CardRoomOnly("server"), p.Mate.Ours, true}, {locales.CardYouHere(), p.Mate.Mine, true}, {locales.CardRestHere(), p.Mate.Theirs, false}})
}

// ---------- 一個頻道 ----------

const fewHere = 50 // 不到這麼多則，排行和用詞都看不出來

func channelBody(a *app.App, x *app.ServerSpot) {
	p, c := &x.Person, &x.Channel
	n := say.WithThem(p) + p.Theirs // 有別人的話的部分，才看得出下面那些
	ui.Text(chanLine(x)).Style(look.H1, s.LineHeight(1.4))
	aloneHere(a, p)
	ui.Show(func() bool { return isOff(a, c) }, func() {
		ui.Row().Style(s.Padding(10, 12, 10, 16), s.Gap(12), s.Align(s.Center), s.Radius(10), s.Background(look.Side), s.NoShrink(true)).Children(func() {
			look.Icon("ban", 16).Style(look.Muted)
			ui.Text(locales.ServerOffNote()).Style(look.Rest, s.FontSize(13), s.LineHeight(1.5))
			look.Act(look.Small(look.Plain), locales.ServerCountAgain(), "").OnClick(func() { a.CountChannel(*c, true) })
		})
	})
	olderLine(a, p.Older)
	if p.Speakers > 1 {
		ui.Column().Children(func() { talkers(p) })
	}
	if p.Mine > 0 {
		if x.Rest.N < parts.MinCompare && p.Mine >= parts.MinCompare {
			tooFew(locales.ServerDiffTitle(), locales.ServerRestFew(x.Rest.N))
		} else if p.Mine+p.Theirs >= fewHere {
			parts.RoomDiffs(p, tone.Usual{N: max(x.Rest.N, parts.MinCompare), Len: x.Rest.Len, Burst: x.Rest.Burst, Emoji: x.Rest.Emoji}, parts.Elsewhere, 0)
		}
	}
	if p.OnlyMe() {
		mateWords(a, []wordSet{{locales.CardYouHere(), p.Mate.Mine, true}})
		spotMonths(a, x)
		return
	}
	if n < fewHere {
		if n > 0 {
			tooFew(locales.ServerCantTell(), locales.ServerTooFew(n, fewHere))
		}
		spotMonths(a, x)
		return
	}
	switch {
	case x.Other < fewHere:
		tooFew(locales.ServerWords(), locales.ServerOtherFew(x.Other))
	case len(x.Words)+len(p.Mate.Mine) == 0:
		tooFew(locales.ServerWords(), locales.ServerSameWords())
	default:
		mateWords(a, []wordSet{{locales.ServerEveryoneSays(), x.Words, false}, {locales.CardYouHere(), p.Mate.Mine, true}})
	}
	spotMonths(a, x)
	rankings(a, x.Ranks, "channel")
}

func tooFew(title, text string) {
	ui.Column().Children(func() { charts.Section(title, text) })
}

// chanLine 用一句話講完你在這個頻道的樣子。
func chanLine(x *app.ServerSpot) string {
	p := &x.Person
	switch {
	case p.Mine+p.Theirs == 0 && p.Older.All > 0:
		return locales.ServerNobodyNow()
	case p.Mine+p.Theirs == 0:
		return locales.ServerNobody()
	case p.Mine == 0 && p.Speakers == 1:
		return locales.ServerOnlyOne(p.Talk[0].Name)
	case p.Mine == 0:
		return locales.ServerOthersOnly(p.Speakers)
	case p.Rank == 0:
		return aloneLine(p)
	case p.Speakers == 1 && p.Alone == 0:
		return locales.ServerJustYou(say.Msgs(p.Mine))
	}
	return roomLine(p, x.Rest, elseSelf)
}

// saidHere 是你說了幾則、全部幾則。有些只有你說的話，就要說清楚。
func saidHere(mine, all, alone int) string {
	switch {
	case alone > 0 && alone == all:
		return locales.ServerSaidAlone(say.MsgsRound(mine))
	case alone > 0:
		return locales.ServerSaidSome(say.MsgsRound(mine), say.MsgsRound(alone))
	}
	return locales.ServerSaidAll(say.MsgsRound(mine), say.MsgsRound(all))
}

// aloneHere 說明這裡有哪些只有你說的話。
func aloneHere(a *app.App, p *tone.Person) {
	if p.OnlyMe() {
		aloneNote(a, true)
	} else {
		alonePart(p)
	}
}

// spotMonths 是哪個月最熱鬧。點一個月就打開那時候的對話。
func spotMonths(a *app.App, x *app.ServerSpot) {
	m := x.Spot.Months
	some := 0
	total := 0
	for k := range m.At {
		if m.At[k] > 0 {
			some++
		}
		total += m.Mine[k] + m.Theirs[k]
	}
	if some == 0 {
		return
	}
	month := func(k int) string { return say.MonthYear(time.UnixMilli(m.At[k])) }
	if x.OnlyMe() { // 沒有別人的話，不能說哪個月熱鬧
		if some < 3 {
			return
		}
		c := charts.MonthLine{Title: locales.ServerMyMonths(), Sub: locales.ServerMyMonthsSub(), What: locales.ServerMyMonthsWhat(), Unit: locales.UnitMsgsAxis(),
			From: time.UnixMilli(m.From), Mine: m.Mine, Height: 150, Pick: toMonth(a, x)}
		if m.Best >= 0 {
			c.Title = locales.ServerYouMost(month(m.Best), say.Msgs(m.Mine[m.Best]))
		}
		ui.Column().Children(c.Draw)
		return
	}
	if some < 3 {
		in := ""
		for k := range m.At {
			if m.At[k] > 0 {
				one := month(k) + " " + say.Msgs(m.Mine[k]+m.Theirs[k])
				if in != "" {
					one = locales.UiJoin(in, one)
				}
				in = one
			}
		}
		tooFew(locales.ServerWhenBusy(), locales.ServerFewMonths(map[bool]string{true: "one", false: "two"}[some == 1], in))
		return
	}
	c := charts.MonthLine{Sub: locales.ServerMonthsSub(), What: locales.ServerMonthsWhat(), Unit: locales.UnitMsgsAxis(),
		From: time.UnixMilli(m.From), Mine: m.Mine, Others: m.Theirs, Other: locales.NameTheRest(), Height: 150}
	switch {
	case m.Best >= 0:
		c.Title = locales.ServerBusiest(month(m.Best), say.Msgs(m.Mine[m.Best]+m.Theirs[m.Best]))
	case total < fewHere:
		c.Title = locales.ServerFewForBusy(total)
	default:
		c.Title = locales.ServerNoBusy()
	}
	c.Pick = toMonth(a, x)
	ui.Column().Children(c.Draw)
}

// toMonth 打開這裡那個月的對話。
func toMonth(a *app.App, x *app.ServerSpot) func(time.Time) {
	id, m := x.Channel.ID, x.Spot.Months
	if id == "" {
		id = x.Server.ID
	}
	return func(t time.Time) {
		a.OpenRecord(id, nearMonth(&tone.Journey{First: tone.Said{T: m.From}, At: m.At}, t), "")
	}
}

// 頻道種類在 say.ChanKind 是拿來判斷的中文，顯示時才換字。
var _ = say.Hear(
	say.As("討論串", say.Just(locales.ServerKindThread)),
	say.As("語音", say.Just(locales.ServerKindVoice)),
	say.As("舞台", say.Just(locales.ServerKindStage)),
	say.As("公告", say.Just(locales.ServerKindNews)),
	say.As("論壇", say.Just(locales.ServerKindForum)),
	say.As("媒體", say.Just(locales.ServerKindMedia)),
)
