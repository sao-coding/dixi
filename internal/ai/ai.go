// Package ai 是 Dixi 用到 AI 的那幾個動作。實際跟哪一家講話在 internal/agy 和 internal/claudecli。
package ai

import (
	"context"

	"dixi/internal/agy"
	"dixi/internal/claudecli"
)

// Tools 是這段對話准 AI 用什麼。
type Tools int

const (
	NoTools Tools = iota // 現在全部都用這個。代筆貼的網址由 Dixi 自己讀好再交給 AI
	ReadWeb              // 只能讀網頁；目前沒有功能用到
)

// Session 是一段連續的對話。
type Session interface {
	// Ask 送一句話並等完整回覆。partial 會收到目前為止的文字，可以是 nil。
	Ask(ctx context.Context, text string, partial func(string)) (string, error)
	Close()
}

// Model 是可以選的一個模型。
type Model struct{ ID, Name string }

// Provider 是一種 AI。
type Provider interface {
	ID() string
	Name() string  // 畫面上的名字
	Maker() string // 內容最後送到哪一家
	Find() string  // 程式在哪裡，空字串是找不到
	Missing() error
	Start(model string, tools Tools) (Session, error)
	Models(ctx context.Context) ([]Model, error)
	Known() []Model // 不用問就知道的清單，畫面一開始就有名字可以顯示；要問才知道的回傳空的
	Defaults() (writer, chatter string)
}

const (
	Antigravity = "agy"
	Claude      = "claude"
)

// IDs 是能選的 AI，照畫面上的順序。
var IDs = []string{Antigravity, Claude}

// New 回傳那一種 AI，認不得的當作 Antigravity。claudePath 是使用者手動選的 claude 位置。
func New(id, claudePath string) Provider {
	if id == Claude {
		return claude{claudePath}
	}
	return antigravity{}
}

// Once 開一段不用工具的對話、問一句就關掉。
func Once(ctx context.Context, p Provider, model, prompt string, partial func(string)) (string, error) {
	s, err := p.Start(model, NoTools)
	if err != nil {
		return "", err
	}
	defer s.Close()
	return s.Ask(ctx, prompt, partial)
}

type antigravity struct{}

func (antigravity) ID() string                 { return Antigravity }
func (antigravity) Name() string               { return "Antigravity" }
func (antigravity) Maker() string              { return "Google" }
func (antigravity) Find() string               { return agy.Find() }
func (antigravity) Missing() error             { return agy.ErrMissing }
func (antigravity) Defaults() (string, string) { return agy.Writer, agy.Chatter }

// Antigravity 的啟動參數本來就在沙箱裡跑，兩種工具權限的做法在 internal/agy。
func (antigravity) Start(model string, _ Tools) (Session, error) {
	s, err := agy.Start(model)
	if err != nil {
		return nil, err // 不能把空指標裝進介面
	}
	return s, nil
}

func (antigravity) Known() []Model { return nil }

func (antigravity) Models(ctx context.Context) ([]Model, error) {
	ms, err := agy.Models(ctx)
	out := make([]Model, len(ms))
	for i, m := range ms {
		out[i] = Model(m)
	}
	return out, err
}

type claude struct{ path string }

func (claude) ID() string                 { return Claude }
func (claude) Name() string               { return "Claude Code" }
func (claude) Maker() string              { return "Anthropic" }
func (c claude) Find() string             { return claudecli.Find(c.path) }
func (claude) Missing() error             { return claudecli.ErrMissing }
func (claude) Defaults() (string, string) { return claudecli.Writer, claudecli.Chatter }

func (c claude) Start(model string, tools Tools) (Session, error) {
	s, err := claudecli.Start(c.Find(), model, tools == ReadWeb)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (c claude) Models(context.Context) ([]Model, error) { return c.Known(), nil }

// Claude 的模型清單是固定的，還沒裝也列得出名字。
func (claude) Known() []Model {
	out := make([]Model, len(claudecli.Models))
	for i, m := range claudecli.Models {
		out[i] = Model(m)
	}
	return out
}
