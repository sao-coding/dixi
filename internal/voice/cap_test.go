package voice

import (
	"strings"
	"testing"

	"dixi/internal/lang"
	"dixi/internal/tone"
)

func TestCapText(t *testing.T) {
	cases := []struct {
		name   string
		cap    tone.Cap
		langID string
		want   string
	}{
		{
			name:   "繁體中文",
			cap:    tone.Cap{Lines: 2, Chars: 12},
			langID: lang.Default,
			want:   "這次最多 2 則、共 12 個字，需要的話可以寫長。",
		},
		{
			name:   "預設回退繁體",
			cap:    tone.Cap{Lines: 1, Chars: 4},
			langID: "",
			want:   "這次最多 1 則、共 4 個字，需要的話可以寫長。",
		},
		{
			name:   "簡體中文",
			cap:    tone.Cap{Lines: 3, Chars: 16},
			langID: lang.ZhHans,
			want:   "这次最多 3 条、共 16 个字，需要的话可以写长。",
		},
		{
			name:   "英文複數",
			cap:    tone.Cap{Lines: 2, Chars: 12},
			langID: "en",
			want:   "At most 2 messages and 12 characters total this time; write longer if needed.",
		},
		{
			name:   "英文單數",
			cap:    tone.Cap{Lines: 1, Chars: 1},
			langID: "en-US",
			want:   "At most 1 message and 1 character total this time; write longer if needed.",
		},
		{
			name:   "無效上限回空字串",
			cap:    tone.Cap{Lines: 0, Chars: 8},
			langID: lang.Default,
			want:   "",
		},
		{
			name:   "負數上限回空字串",
			cap:    tone.Cap{Lines: 2, Chars: -1},
			langID: "en",
			want:   "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := CapText(tc.cap, tc.langID)
			if got != tc.want {
				t.Errorf("CapText(%+v, %q) = %q，預期 %q", tc.cap, tc.langID, got, tc.want)
			}
			for _, forbid := range []string{"至少", "最少", "at least", "minimum"} {
				if strings.Contains(strings.ToLower(got), forbid) {
					t.Errorf("不該出現下限字眼 %q：%q", forbid, got)
				}
			}
		})
	}
}
