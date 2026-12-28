package tonetest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// WriteBig 產生一份比較大的虛構匯出，分析要花一點時間，拿來測分析到一半做別的事。
func WriteBig(dir string) error {
	enc := func(s string) (out string) {
		for _, c := range []byte(s) {
			out += string(rune(c))
		}
		return out
	}
	me := enc("測試本人")
	bits := []string{"今天", "晚上", "等等", "好啊", "可以", "不要", "吃飯", "走吧", "真的", "累了", "睡覺", "開會", "作業", "哈哈", "天氣", "公車"}
	for k, name := range []string{"大量一", "大量二", "大量三", "大量四", "大量五", "大量六"} {
		var ms []map[string]any
		for i := range 9000 {
			who := me
			if i%5 == 0 || i%5 == 2 {
				who = enc(name)
			}
			t := int64(1500000000000) + int64(i/5)*40*3600e3 + int64(k)*1e6 + int64(i%5)*30e3
			ms = append(ms, map[string]any{"sender_name": who, "timestamp_ms": t, "content": enc(bits[i%16] + bits[i*7/3%16] + bits[(i/5+k)%16] + bits[i/11%16])})
		}
		b, err := json.Marshal(map[string]any{"title": enc(name), "participants": []map[string]string{{"name": enc(name)}, {"name": me}}, "messages": ms})
		if err != nil {
			return err
		}
		d := filepath.Join(dir, "facebook-big", "messages", "inbox", fmt.Sprintf("big_%d", k))
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(d, "message_1.json"), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}
