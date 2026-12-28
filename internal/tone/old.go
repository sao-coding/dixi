package tone

// 換成固定代號之前存的分析結果只有中文名稱。讀出來時補上代號，之後一律認代號。
// 放在 UnmarshalJSON，每一條讀檔的路都會經過。

import (
	"encoding/json"

	"dixi/internal/chat"
	"dixi/internal/lang"
)

func (r *Rate) UnmarshalJSON(b []byte) error {
	type plain Rate
	err := json.Unmarshal(b, (*plain)(r))
	if r.ID == "" {
		r.ID = lang.OldID(r.Name)
	}
	return err
}

func (t *Trend) UnmarshalJSON(b []byte) error {
	type plain Trend
	err := json.Unmarshal(b, (*plain)(t))
	if t.ID == "" {
		t.ID = lang.OldID(t.Name)
	}
	return err
}

func (r *LenRate) UnmarshalJSON(b []byte) error {
	type plain LenRate
	err := json.Unmarshal(b, (*plain)(r))
	if r.ID == "" {
		r.ID = lang.OldID(r.Name)
	}
	return err
}

// UnmarshalJSON 把舊的習慣鍵換成新的，不然使用者取消勾選的會對不上。
func (h *Habit) UnmarshalJSON(b []byte) error {
	type plain Habit
	err := json.Unmarshal(b, (*plain)(h))
	h.Key = lang.HabitKey(h.Key)
	return err
}

// picID 是非文字種類在 Rate 裡的代號。
func picID(p chat.Pic) string { return lang.OldID(PicName(p)) }
