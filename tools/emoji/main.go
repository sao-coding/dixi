// 把 Twemoji 的 COLRv0 字型縮成「只有 Windows 10 畫不出來的那些」，給 assets/emoji/DixiEmoji.ttf 用。
//
//	go run ./tools/emoji <twemoji-colrv0.ttf> <Windows 10 的 seguiemj.ttf> assets/emoji/DixiEmoji.ttf
//
// 做法是字形編號不動，只把用不到的外框清空、把字元表和顏色表砍到剩要的：
// 第二個檔案（系統字型）有的字元一律不收，所以系統畫得出來的 emoji 不會換成別的畫風。
package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"os"
	"slices"
)

var be = binary.BigEndian

type font struct {
	sfnt   uint32
	tables map[string][]byte
}

// parse 讀 ttf；ttc 只讀第一套。
func parse(b []byte) font {
	base := 0
	if string(b[:4]) == "ttcf" {
		base = int(be.Uint32(b[12:]))
	}
	f := font{be.Uint32(b[base:]), map[string][]byte{}}
	for i := range int(be.Uint16(b[base+4:])) {
		r := b[base+12+16*i:]
		off, n := be.Uint32(r[8:]), be.Uint32(r[12:])
		f.tables[string(r[:4])] = b[off : off+n]
	}
	return f
}

// chars 是字元表（format 12）裡的字元和字形。
func (f font) chars() map[rune]uint16 {
	t := f.tables["cmap"]
	m := map[rune]uint16{}
	for i := range int(be.Uint16(t[2:])) {
		s := t[be.Uint32(t[8+8*i:]):]
		if be.Uint16(s) != 12 {
			continue
		}
		for g := range int(be.Uint32(s[12:])) {
			r := s[16+12*g:]
			first, last, id := be.Uint32(r), be.Uint32(r[4:]), be.Uint32(r[8:])
			for c := first; c <= last; c++ {
				m[rune(c)] = uint16(id + c - first)
			}
		}
	}
	return m
}

type ligature struct {
	parts []uint16 // 含第一個
	to    uint16
}

// ligatures 讀 GSUB 的合字（lookup type 4），Twemoji 用它把好幾個字元組成一個 emoji。
func (f font) ligatures() []ligature {
	g := f.tables["GSUB"]
	ll := g[be.Uint16(g[8:]):]
	var out []ligature
	for i := range int(be.Uint16(ll)) {
		l := ll[be.Uint16(ll[2+2*i:]):]
		if be.Uint16(l) != 4 {
			log.Fatalf("沒處理過的 lookup type %d", be.Uint16(l))
		}
		for j := range int(be.Uint16(l[4:])) {
			s := l[be.Uint16(l[6+2*j:]):]
			cov := coverage(s[be.Uint16(s[2:]):])
			for k := range int(be.Uint16(s[4:])) {
				set := s[be.Uint16(s[6+2*k:]):]
				for n := range int(be.Uint16(set)) {
					x := set[be.Uint16(set[2+2*n:]):]
					lg := ligature{parts: []uint16{cov[k]}, to: be.Uint16(x)}
					for c := range int(be.Uint16(x[2:])) - 1 {
						lg.parts = append(lg.parts, be.Uint16(x[4+2*c:]))
					}
					out = append(out, lg)
				}
			}
		}
	}
	return out
}

func coverage(c []byte) []uint16 {
	var out []uint16
	switch be.Uint16(c) {
	case 1:
		for i := range int(be.Uint16(c[2:])) {
			out = append(out, be.Uint16(c[4+2*i:]))
		}
	case 2:
		for i := range int(be.Uint16(c[2:])) {
			r := c[4+6*i:]
			for g := int(be.Uint16(r)); g <= int(be.Uint16(r[2:])); g++ {
				out = append(out, uint16(g))
			}
		}
	}
	return out
}

// cmap 只寫一張 format 12（Windows 的 3/10）。
func cmap(m map[rune]uint16) []byte {
	cs := make([]rune, 0, len(m))
	for c := range m {
		cs = append(cs, c)
	}
	slices.Sort(cs)
	var groups [][3]uint32
	for _, c := range cs {
		id := uint32(m[c])
		if n := len(groups) - 1; n >= 0 && uint32(c) == groups[n][1]+1 && id == groups[n][2]+uint32(c)-groups[n][0] {
			groups[n][1] = uint32(c)
			continue
		}
		groups = append(groups, [3]uint32{uint32(c), uint32(c), id})
	}
	t := []byte{0, 0, 0, 1, 0, 3, 0, 10, 0, 0, 0, 12}
	t = append(t, 0, 12, 0, 0)
	t = be.AppendUint32(t, uint32(16+12*len(groups)))
	t = be.AppendUint32(t, 0)
	t = be.AppendUint32(t, uint32(len(groups)))
	for _, g := range groups {
		for _, v := range g {
			t = be.AppendUint32(t, v)
		}
	}
	return t
}

// colr 只留 keep 裡的底字和它們的圖層，順便回傳用到的圖層字形。
func colr(t []byte, keep map[uint16]bool) ([]byte, []uint16, int) {
	bases := t[be.Uint32(t[4:]):]
	layers := t[be.Uint32(t[8:]):]
	var bs, ls []byte
	var used []uint16
	n := 0
	for i := range int(be.Uint16(t[2:])) {
		r := bases[6*i:]
		id, first, count := be.Uint16(r), int(be.Uint16(r[2:])), int(be.Uint16(r[4:]))
		if !keep[id] {
			continue
		}
		bs = be.AppendUint16(bs, id)
		bs = be.AppendUint16(bs, uint16(len(ls)/4))
		bs = be.AppendUint16(bs, uint16(count))
		for j := first; j < first+count; j++ {
			used = append(used, be.Uint16(layers[4*j:]))
		}
		ls = append(ls, layers[4*first:4*(first+count)]...)
		n++
	}
	out := be.AppendUint16(nil, 0)
	out = be.AppendUint16(out, uint16(n))
	out = be.AppendUint32(out, 14)
	out = be.AppendUint32(out, uint32(14+len(bs)))
	out = be.AppendUint16(out, uint16(len(ls)/4))
	return append(append(out, bs...), ls...), used, n
}

// glyf 把用不到的字形清空，字形編號不變。
func glyf(f font, used map[uint16]bool) (data, loca []byte) {
	long := be.Uint16(f.tables["head"][50:]) == 1
	at := func(i int) int {
		if long {
			return int(be.Uint32(f.tables["loca"][4*i:]))
		}
		return 2 * int(be.Uint16(f.tables["loca"][2*i:]))
	}
	n := int(be.Uint16(f.tables["maxp"][4:]))
	g := f.tables["glyf"]
	// 組合字形要連它用到的一起留
	var add func(id int)
	add = func(id int) {
		b := g[at(id):at(id+1)]
		if len(b) < 10 || int16(be.Uint16(b)) >= 0 {
			return
		}
		for p := 10; ; {
			flags, part := be.Uint16(b[p:]), be.Uint16(b[p+2:])
			used[part] = true
			add(int(part))
			p += 6
			if flags&1 != 0 {
				p += 2
			}
			switch {
			case flags&8 != 0:
				p += 2
			case flags&0x40 != 0:
				p += 4
			case flags&0x80 != 0:
				p += 8
			}
			if flags&0x20 == 0 {
				return
			}
		}
	}
	for id := range n {
		if used[uint16(id)] {
			add(id)
		}
	}
	for id := range n {
		loca = be.AppendUint32(loca, uint32(len(data)))
		if used[uint16(id)] {
			data = append(data, g[at(id):at(id+1)]...)
			for len(data)%4 != 0 {
				data = append(data, 0)
			}
		}
	}
	return data, be.AppendUint32(loca, uint32(len(data)))
}

func sum(b []byte) (s uint32) {
	for i := 0; i < len(b); i += 4 {
		var w [4]byte
		copy(w[:], b[i:])
		s += be.Uint32(w[:])
	}
	return s
}

func build(f font) []byte {
	var tags []string
	for t := range f.tables {
		tags = append(tags, t)
	}
	slices.Sort(tags)
	n := len(tags)
	log2 := 0
	for 1<<(log2+1) <= n {
		log2++
	}
	out := be.AppendUint32(nil, f.sfnt)
	for _, v := range []int{n, 16 << log2, log2, 16*n - 16<<log2} {
		out = be.AppendUint16(out, uint16(v))
	}
	off := 12 + 16*n
	var body []byte
	head := 0
	for _, t := range tags {
		d := f.tables[t]
		if t == "head" {
			head = off + len(body)
		}
		out = append(out, t...)
		out = be.AppendUint32(out, sum(d))
		out = be.AppendUint32(out, uint32(off+len(body)))
		out = be.AppendUint32(out, uint32(len(d)))
		body = append(body, d...)
		for len(body)%4 != 0 {
			body = append(body, 0)
		}
	}
	out = append(out, body...)
	be.PutUint32(out[head+8:], 0xB1B0AFBA-sum(out))
	return out
}

func main() {
	log.SetFlags(0)
	if len(os.Args) != 4 {
		log.Fatal("用法：go run ./tools/emoji <twemoji-colrv0.ttf> <seguiemj.ttf> <輸出.ttf>")
	}
	read := func(p string) font {
		b, err := os.ReadFile(p)
		if err != nil {
			log.Fatal(err)
		}
		return parse(b)
	}
	f, system := read(os.Args[1]), read(os.Args[2]).chars()
	all := f.chars()

	// 系統沒有的圖形字元
	chars := map[rune]uint16{}
	keep := map[uint16]bool{}
	for c, id := range all {
		if _, ok := system[c]; !ok && c >= 0x2000 && !(c >= 0xE000 && c <= 0xF8FF) && !(c >= 0xE0000 && c <= 0xE007F) {
			chars[c], keep[id] = id, true
		}
	}
	added := len(chars)
	fresh := map[uint16]bool{}
	for id := range keep {
		fresh[id] = true
	}

	// 含有新字元的組合（膚色、握手之類）也留著
	var ligs []ligature
	for _, l := range f.ligatures() {
		if slices.ContainsFunc(l.parts, func(g uint16) bool { return fresh[g] }) {
			ligs = append(ligs, l)
			keep[l.to] = true
		}
	}
	// 組合裡的零件（膚色、連接字元）也要在字元表裡，字型才組得起來
	need := map[uint16]bool{}
	for _, l := range ligs {
		for _, p := range l.parts {
			need[p] = true
		}
	}
	for c, id := range all {
		if need[id] {
			chars[c] = id
		}
	}

	colors, layers, bases := colr(f.tables["COLR"], keep)
	used := map[uint16]bool{0: true}
	for id := range keep {
		used[id] = true
	}
	for _, id := range layers {
		used[id] = true
	}
	data, loca := glyf(f, used)
	f.tables["cmap"], f.tables["COLR"], f.tables["glyf"], f.tables["loca"] = cmap(chars), colors, data, loca
	head := slices.Clone(f.tables["head"])
	be.PutUint32(head[8:], 0)
	be.PutUint16(head[50:], 1)
	f.tables["head"] = head
	post := slices.Clone(f.tables["post"][:32])
	be.PutUint32(post, 0x00030000) // 不存字形名稱
	f.tables["post"] = post

	out := build(f)
	if err := os.WriteFile(os.Args[3], out, 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("新字元 %d 個、組合 %d 個、彩色字形 %d 個，%d bytes\n", added, len(ligs), bases, len(out))
}
