package core

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"dixi/internal/chat"
	"dixi/internal/tone"
)

// MeCandidate 是一個平台上可能是「你」的帳號。
type MeCandidate struct {
	Name string // 顯示和設定用的名稱，跟設定檔和桌面程式一致
	ID   string // 平台給的帳號編號，沒有就是空的
}

// MeSource 是一個平台目前「你是誰」的狀態和候選帳號。
type MeSource struct {
	Source     string
	Name       string        // 平台名稱，例如 Discord、LINE
	Me         string        // 目前認出來的「你」，空的是還沒定下來
	MeID       string        // 目前「你」的帳號編號，沒有就是空的
	Convs      int           // 對話或頻道數
	Msgs       int           // 訊息數
	Candidates []MeCandidate // 候選帳號，依常見程度排
}

// MePick 是成功指定的一個平台帳號。
type MePick struct {
	Source string
	Name   string // 平台名稱
	Me     string // 指定後的帳號名稱
	ID     string // 帳號編號，沒有就是空的
}

// MeSources 列出已經匯入的各個平台、目前指定的「你」，以及可以選的帳號。
// 不需要等分析成功就能查，所以還沒選帳號、分析跑不起來的時候也能用。
func (c *Core) MeSources() ([]MeSource, error) {
	if c.Empty() {
		return nil, errors.New("還沒有聊天紀錄。先執行 dixi-cli import <匯出檔>")
	}
	lib, _, err := c.snapshot()
	if err != nil {
		return nil, err
	}
	srcs, _ := librarySources(lib)
	return srcs, nil
}

// Speaker 是在某個平台上說過話的人，讓使用者從裡面找出自己。
type Speaker struct {
	Name string
	Also []string // 帳號和在各個伺服器的暱稱，搜尋時一起找
	N    int      // 說過幾則
	Says string   // 最後說的一句，幫忙認人
	last int64
}

// Has 是名字、帳號或暱稱裡有沒有 q。q 要先轉成小寫。
func (x *Speaker) Has(q string) bool {
	return strings.Contains(strings.ToLower(x.Name), q) || slices.ContainsFunc(x.Also, func(s string) bool { return strings.Contains(strings.ToLower(s), q) })
}

// Speakers 是這個平台上每一個說過話的人，話多的在前面。
// Candidates 只留最前面的幾十個；大伺服器裡只講過一兩句的人不在裡面，要從這裡找。
func (c *Core) Speakers(source string) ([]Speaker, error) {
	lib, _, err := c.snapshot()
	if err != nil {
		return nil, err
	}
	at := map[string]*Speaker{}
	for _, v := range lib.Convs {
		if v.Source != source {
			continue
		}
		for i := range v.Msgs {
			m := &v.Msgs[i]
			if m.Who == "" || m.Kind == chat.System {
				continue
			}
			x := at[m.Who]
			if x == nil {
				x = &Speaker{Name: m.Who}
				at[m.Who] = x
			}
			x.N++
			if n := v.Nick(m.Who); n != "" && n != m.Who && !slices.Contains(x.Also, n) {
				x.Also = append(x.Also, n)
			}
			if m.Kind == chat.Text && m.T >= x.last {
				x.Says, x.last = m.Text, m.T
			}
		}
	}
	users := folkUsernames(lib, source)
	out := make([]Speaker, 0, len(at))
	for _, x := range at {
		x.Also = append(x.Also, users[x.Name]...)
		x.Says = strings.Join(strings.Fields(x.Says), " ")
		if r := []rune(x.Says); len(r) > 60 {
			x.Says = string(r[:60]) + "…"
		}
		out = append(out, *x)
	}
	slices.SortFunc(out, func(a, b Speaker) int { return cmp.Or(cmp.Compare(b.N, a.N), cmp.Compare(a.Name, b.Name)) })
	return out, nil
}

// PickMe 用名稱或帳號編號指定某個平台上哪個是你；source 空的時候會自己找符合的平台。
func (c *Core) PickMe(source, query string) (MePick, error) {
	if c.Empty() {
		return MePick{}, errors.New("還沒有聊天紀錄。先執行 dixi-cli import <匯出檔>")
	}
	lib, _, err := c.snapshot()
	if err != nil {
		return MePick{}, err
	}
	p, err := resolveMe(lib, source, query)
	if err != nil {
		return MePick{}, err
	}
	if err := c.SetMe(p.Source, p.Me); err != nil {
		return MePick{}, err
	}
	if _, _, err := c.snapshot(); err != nil { // 順便把帳號編號學進設定，跟桌面程式一致
		return MePick{}, err
	}
	return p, nil
}

// ApplyMe 套用 --me 參數（可以是「名稱或ID」或「來源=名稱或ID」，多個用逗號分開）。
func (c *Core) ApplyMe(spec string) ([]MePick, error) {
	if c.Empty() {
		return nil, errors.New("還沒有聊天紀錄。先執行 dixi-cli import <匯出檔>")
	}
	lib, _, err := c.snapshot()
	if err != nil {
		return nil, err
	}
	picks, err := resolveMeSpec(lib, spec)
	if err != nil {
		return nil, err
	}
	for _, p := range picks {
		if err := c.SetMe(p.Source, p.Me); err != nil {
			return nil, err
		}
	}
	if _, _, err := c.snapshot(); err != nil {
		return nil, err
	}
	return picks, nil
}

// ResolveMeInLibrary 在記憶體裡的紀錄中解析 --me，不改存檔（給 --dry-run 用）。
func (c *Core) ResolveMeInLibrary(lib *chat.Library, spec string) (map[string]string, []MePick, error) {
	picks, err := resolveMeSpec(lib, spec)
	if err != nil {
		return nil, nil, err
	}
	me := maps.Clone(c.Settings().Mine())
	if me == nil {
		me = map[string]string{}
	}
	for _, p := range picks {
		if p.ID != "" {
			me[p.Source] = chat.ByID(p.ID)
		} else {
			me[p.Source] = p.Me
		}
	}
	return me, picks, nil
}

// NeedMeMessage 把還不知道「你是誰」的情況轉成清楚的白話說明與候選帳號。
func (c *Core) NeedMeMessage(n *tone.NeedMe) string {
	var all []MeSource
	if !c.Empty() {
		all, _ = c.MeSources()
	}
	names := n.Names
	var others []string
	for _, ms := range all {
		if ms.Source == n.Source && len(ms.Candidates) > 0 {
			names = make([]string, len(ms.Candidates))
			for i, cand := range ms.Candidates {
				names[i] = cand.Name
			}
		} else if ms.Source != n.Source && ms.Me == "" && len(ms.Candidates) > 0 {
			others = append(others, sourceLabel(ms.Source))
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "還不知道 %s上哪個帳號是你，所以還沒辦法分析。", sourceLabel(n.Source))
	if len(names) > 0 {
		fmt.Fprintf(&b, "\n可以選的帳號：%s", previewNames(names, 10))
	}
	if len(others) > 0 {
		fmt.Fprintf(&b, "\n另外也還沒指定：%s", strings.Join(others, "、"))
	}
	fmt.Fprintf(&b, "\n請執行 dixi-cli me %s \"名字或編號\" 指定（執行 dixi-cli me 可看完整清單和編號），或在匯入時加上 --me \"名字或編號\"。", n.Source)
	return b.String()
}

func sourceLabel(src string) string {
	if n := chat.SourceName(src); n != src {
		return n + "（" + src + "）"
	}
	return src
}

func previewNames(names []string, limit int) string {
	if len(names) <= limit {
		return strings.Join(names, "、")
	}
	return fmt.Sprintf("%s…等共 %d 個", strings.Join(names[:limit], "、"), len(names))
}

func librarySources(lib *chat.Library) ([]MeSource, map[string][]string) {
	type agg struct {
		convs, msgs int
		seen        map[string]bool
		speakers    map[string]bool
	}
	by := map[string]*agg{}
	for _, c := range lib.Convs {
		a := by[c.Source]
		if a == nil {
			a = &agg{seen: map[string]bool{}, speakers: map[string]bool{}}
			by[c.Source] = a
		}
		if !a.seen[c.ID] {
			a.seen[c.ID] = true
			a.convs++
		}
		a.msgs += len(c.Msgs)
		for _, m := range c.Msgs {
			if m.Who != "" {
				a.speakers[m.Who] = true
			}
		}
	}
	var order []string
	for _, x := range chat.Sources() {
		if by[x.ID] != nil {
			order = append(order, x.ID)
		}
	}
	var extra []string
	for src := range by {
		if !slices.Contains(order, src) {
			extra = append(extra, src)
		}
	}
	sort.Strings(extra)
	order = append(order, extra...)

	out := make([]MeSource, 0, len(order))
	speakers := make(map[string][]string, len(order))
	for _, src := range order {
		a := by[src]
		ms := MeSource{
			Source: src,
			Name:   chat.SourceName(src),
			Me:     lib.Me[src],
			MeID:   lib.Folk.ID(src, lib.Me[src]),
			Convs:  a.convs,
			Msgs:   a.msgs,
		}
		var list []string
		seen := map[string]bool{}
		for _, name := range lib.Candidates[src] {
			if !seen[name] {
				seen[name] = true
				list = append(list, name)
			}
			ms.Candidates = append(ms.Candidates, MeCandidate{Name: name, ID: lib.Folk.ID(src, name)})
		}
		var rest []string
		for name := range a.speakers {
			if !seen[name] {
				rest = append(rest, name)
			}
		}
		sort.Strings(rest)
		speakers[src] = append(list, rest...)
		out = append(out, ms)
	}
	return out, speakers
}

func resolveMeSpec(lib *chat.Library, spec string) ([]MePick, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, errors.New("要用 --me 指定帳號名稱或編號")
	}
	parts := []string{spec}
	if strings.Contains(spec, ",") {
		raw := strings.Split(spec, ",")
		allPair := len(raw) > 1
		for _, r := range raw {
			src, _, ok := strings.Cut(strings.TrimSpace(r), "=")
			if !ok || !knownSourceName(lib, strings.TrimSpace(src)) {
				allPair = false
				break
			}
		}
		if allPair {
			parts = raw
		}
	}
	var picks []MePick
	picked := map[string]bool{}
	for _, part := range parts {
		part = strings.TrimSpace(part)
		src, query := "", part
		if s, q, ok := strings.Cut(part, "="); ok && knownSourceName(lib, strings.TrimSpace(s)) {
			src, query = strings.TrimSpace(s), strings.TrimSpace(q)
		}
		p, err := resolveMe(lib, src, query)
		if err != nil {
			return nil, err
		}
		if picked[p.Source] {
			return nil, fmt.Errorf("重複指定了 %s", sourceLabel(p.Source))
		}
		picked[p.Source] = true
		picks = append(picks, p)
	}
	return picks, nil
}

func knownSourceName(lib *chat.Library, s string) bool {
	if s == "" {
		return false
	}
	for _, x := range chat.Sources() {
		if strings.EqualFold(x.ID, s) || strings.EqualFold(x.Name, s) {
			return true
		}
	}
	for _, c := range lib.Convs {
		if strings.EqualFold(c.Source, s) || strings.EqualFold(chat.SourceName(c.Source), s) {
			return true
		}
	}
	return false
}

func resolveMe(lib *chat.Library, source, query string) (MePick, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return MePick{}, errors.New("要給帳號名稱或編號")
	}
	srcs, speakers := librarySources(lib)
	if source != "" {
		src := matchSource(srcs, source)
		if src == "" {
			return MePick{}, fmt.Errorf("沒有「%s」這個來源。執行 dixi-cli me 看有哪些", source)
		}
		c, err := matchCandidate(lib, src, speakers[src], query)
		if err != nil {
			return MePick{}, err
		}
		return MePick{Source: src, Name: chat.SourceName(src), Me: c.Name, ID: c.ID}, nil
	}

	var unselected, selected []MeSource
	for _, ms := range srcs {
		if ms.Me == "" {
			unselected = append(unselected, ms)
		} else {
			selected = append(selected, ms)
		}
	}
	search := func(group []MeSource) (hits []MePick, errs []error) {
		for _, ms := range group {
			c, err := matchCandidate(lib, ms.Source, speakers[ms.Source], query)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			hits = append(hits, MePick{Source: ms.Source, Name: ms.Name, Me: c.Name, ID: c.ID})
		}
		return hits, errs
	}
	if len(unselected) > 0 {
		hits, errs := search(unselected)
		switch len(hits) {
		case 1:
			return hits[0], nil
		case 0:
			// 如果有曖昧錯誤（同名好幾個），直接報那個更清楚
			for _, err := range errs {
				if strings.Contains(err.Error(), "請改用完整名稱或編號") {
					return MePick{}, err
				}
			}
		default:
			return MePick{}, ambiguousSourceErr(query, hits)
		}
	}
	hits, errs := search(selected)
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		for _, err := range errs {
			if strings.Contains(err.Error(), "請改用完整名稱或編號") {
				return MePick{}, err
			}
		}
		if len(unselected) == 1 {
			_, err := matchCandidate(lib, unselected[0].Source, speakers[unselected[0].Source], query)
			return MePick{}, err
		}
		if len(srcs) == 1 {
			_, err := matchCandidate(lib, srcs[0].Source, speakers[srcs[0].Source], query)
			return MePick{}, err
		}
		var names []string
		for _, ms := range srcs {
			names = append(names, ms.Source)
		}
		return MePick{}, fmt.Errorf("找不到「%s」。可以指定的來源：%s，執行 dixi-cli me 看候選帳號", query, strings.Join(names, "、"))
	default:
		return MePick{}, ambiguousSourceErr(query, hits)
	}
}

func ambiguousSourceErr(query string, hits []MePick) error {
	var where []string
	for _, h := range hits {
		where = append(where, sourceLabel(h.Source))
	}
	return fmt.Errorf("好幾個平台都有「%s」（%s），請寫清楚平台，例如 --me %s=%s", query, strings.Join(where, "、"), hits[0].Source, query)
}

func matchSource(srcs []MeSource, s string) string {
	for _, ms := range srcs {
		if ms.Source == s {
			return ms.Source
		}
	}
	for _, ms := range srcs {
		if strings.EqualFold(ms.Source, s) || strings.EqualFold(ms.Name, s) {
			return ms.Source
		}
	}
	return ""
}

func matchCandidate(lib *chat.Library, src string, speakers []string, query string) (MeCandidate, error) {
	if name := lib.Folk.Name(src, query); name != "" && slices.Contains(speakers, name) {
		return MeCandidate{Name: name, ID: query}, nil
	}
	if slices.Contains(speakers, query) {
		return MeCandidate{Name: query, ID: lib.Folk.ID(src, query)}, nil
	}
	var exactFold []string
	for _, s := range speakers {
		if strings.EqualFold(s, query) {
			exactFold = append(exactFold, s)
		}
	}
	switch len(exactFold) {
	case 1:
		return MeCandidate{Name: exactFold[0], ID: lib.Folk.ID(src, exactFold[0])}, nil
	case 0:
	default:
		return MeCandidate{}, ambiguousCandidateErr(lib, src, query, exactFold)
	}

	users := folkUsernames(lib, src)
	var partial []string
	for _, s := range speakers {
		nick, user := splitNickUser(s)
		if nick != "" && strings.EqualFold(nick, query) || user != "" && strings.EqualFold(user, query) || slices.ContainsFunc(users[s], func(u string) bool { return strings.EqualFold(u, query) }) {
			partial = append(partial, s)
		}
	}
	switch len(partial) {
	case 1:
		return MeCandidate{Name: partial[0], ID: lib.Folk.ID(src, partial[0])}, nil
	case 0:
		if cs := lib.Candidates[src]; len(cs) > 0 {
			return MeCandidate{}, fmt.Errorf("%s 裡沒有「%s」這個人。可以選：%s（執行 dixi-cli me 看完整清單和編號）", src, query, previewNames(cs, 8))
		}
		return MeCandidate{}, fmt.Errorf("%s 裡沒有「%s」這個人", src, query)
	default:
		return MeCandidate{}, ambiguousCandidateErr(lib, src, query, partial)
	}
}

func ambiguousCandidateErr(lib *chat.Library, src, query string, hits []string) error {
	var items []string
	for _, h := range hits {
		if id := lib.Folk.ID(src, h); id != "" && id != h {
			items = append(items, fmt.Sprintf("%s（ID: %s）", h, id))
		} else {
			items = append(items, h)
		}
	}
	return fmt.Errorf("%s 裡有 %d 個「%s」，請改用完整名稱或編號：%s", src, len(hits), query, strings.Join(items, "、"))
}

func splitNickUser(s string) (nick, user string) {
	if i := strings.LastIndex(s, "（"); i > 0 && strings.HasSuffix(s, "）") {
		return s[:i], strings.TrimSuffix(s[i+len("（"):], "）")
	}
	return "", ""
}

func folkUsernames(lib *chat.Library, src string) map[string][]string {
	out := map[string][]string{}
	for _, a := range lib.Folk.List() {
		if a.Source != src || a.JSON == "" {
			continue
		}
		var meta struct {
			IDs []struct {
				Type  string `json:"type"`
				Value string `json:"value"`
			} `json:"ids"`
		}
		if json.Unmarshal([]byte(a.JSON), &meta) != nil {
			continue
		}
		label := lib.Folk.Name(src, a.ID)
		if label == "" {
			continue
		}
		for _, id := range meta.IDs {
			if id.Type == "username" && id.Value != "" && !slices.Contains(out[label], id.Value) {
				out[label] = append(out[label], id.Value)
			}
		}
	}
	return out
}
