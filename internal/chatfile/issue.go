package chatfile

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Level 是問題的輕重。
type Level int

const (
	// Warn：讀得進來，但建議修正。
	Warn Level = iota
	// Error：這一行、這個欄位或這個檔案用不了。
	Error
)

// Issue 是一個問題。所有欄位都不含訊息內容或人名。
type Issue struct {
	Level Level
	File  string // 哪個檔
	Line  int    // 第幾行，0 是整個檔案的問題
	Item  int    // 第幾則，只有 .json 才有（整個檔案常常只有一行）
	Field string // 哪個欄位，例如 parts[0].amount
	Text  string // 哪裡不對
}

func (i Issue) String() string {
	var b strings.Builder
	b.WriteString(i.File)
	if i.Line > 0 {
		fmt.Fprintf(&b, " 第 %d 行", i.Line)
	}
	if i.Item > 0 {
		fmt.Fprintf(&b, "（第 %d 則）", i.Item)
	}
	b.WriteString("：")
	if i.Field != "" {
		b.WriteString(i.Field + " ")
	}
	b.WriteString(i.Text)
	return b.String()
}

// maxIssues 是一個檔案最多留幾個問題；超過的只算數量，不佔記憶體。
const maxIssues = 200

// Issues 是一串問題。Errors、Warns 是全部的數量，List 可能只留前面一些。
type Issues struct {
	List          []Issue
	Errors, Warns int
}

func (s *Issues) add(i Issue) {
	if i.Level == Error {
		s.Errors++
	} else {
		s.Warns++
	}
	if len(s.List) < maxIssues {
		s.List = append(s.List, i)
	}
}

func (s *Issues) merge(o Issues) {
	s.List = append(s.List, o.List...)
	s.Errors += o.Errors
	s.Warns += o.Warns
}

var knownNames = sync.OnceValue(func() map[string]bool {
	names := map[string]bool{}
	seen := map[reflect.Type]bool{}
	var walk func(reflect.Type)
	walk = func(t reflect.Type) {
		for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct || t == reflect.TypeFor[time.Time]() || seen[t] {
			return
		}
		seen[t] = true
		for f := range t.Fields() {
			if n, _, _ := strings.Cut(f.Tag.Get("json"), ","); n != "" && n != "-" {
				names[n] = true
				walk(f.Type)
			}
		}
	}
	for _, t := range []reflect.Type{reflect.TypeFor[Manifest](), reflect.TypeFor[Person](), reflect.TypeFor[Message](),
		reflect.TypeFor[clHeader](), reflect.TypeFor[clMember](), reflect.TypeFor[clMessage]()} {
		walk(t)
	}
	return names
})

// fieldPath 把 /parts/0/amount 變成 parts[0].amount。不認得的名字可能是別人的
// 私事，一律換成「…」。
func fieldPath(p jsontext.Pointer) string {
	var b strings.Builder
	for tok := range p.Tokens() {
		if _, err := strconv.ParseUint(tok, 10, 32); err == nil {
			b.WriteString("[" + tok + "]")
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('.')
		}
		if !knownNames()[tok] {
			b.WriteString("…")
			break
		}
		b.WriteString(tok)
	}
	return b.String()
}

// explain 把解析錯誤變成看得懂的話，不帶出檔案裡的任何內容。
func explain(err error) (field, text string) {
	if errors.Is(err, jsontext.ErrDuplicateName) {
		if e, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
			field = fieldPath(e.JSONPointer)
		}
		return field, "同一個欄位出現兩次"
	}
	if e, ok := errors.AsType[*json.SemanticError](err); ok {
		field = fieldPath(e.JSONPointer)
		t := e.GoType
		for t != nil && t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		switch {
		case t == nil:
		case t == reflect.TypeFor[time.Time]():
			return field, "時間寫法不對，要像 2026-12-24T21:05:00+08:00"
		case t.Kind() == reflect.String || t == reflect.TypeFor[flexString]():
			return field, "要用字串（前後加引號）"
		case t.Kind() == reflect.Bool:
			return field, "要用 true 或 false"
		case t.Kind() == reflect.Slice:
			return field, "要用清單 [ ]"
		case t.Kind() == reflect.Struct || t.Kind() == reflect.Map:
			return field, "要用物件 { }"
		case t.Kind() >= reflect.Int && t.Kind() <= reflect.Uint64:
			return field, "要用整數"
		case t.Kind() == reflect.Float64:
			return field, "要用數字"
		}
		return field, "內容的種類不對"
	}
	return "", "不是完整的 JSON"
}
