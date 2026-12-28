package tonetest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// LineMe 是虛構的 LINE 上的你。
const LineMe = "小測 Test"

var lineDays = []string{"日", "一", "二", "三", "四", "五", "六"}

// LineFile 組出一份台灣手機版的 LINE 文字檔。head 是開頭那行，ms 是照時間排好的 {名字, 內容}。
func LineFile(head string, at []time.Time, ms [][2]string) string {
	var b strings.Builder
	b.WriteString("\ufeff" + head + "\n儲存日期：2026/1/31 上午\u20099:05\n")
	day := ""
	for i, m := range ms {
		if d := at[i].Format("2006/1/2") + "（週" + lineDays[at[i].Weekday()] + "）"; d != day {
			day = d
			b.WriteString("\n" + d + "\n")
		}
		b.WriteString(at[i].Format("15:04") + "\t" + m[0] + "\t" + m[1] + "\n")
	}
	return b.String()
}

// WriteLine 產生虛構的 LINE 匯出，資料夾叫 line-test：五個一對一和一個群組，夾著貼圖、通話和收回訊息。
func WriteLine(dir string) error {
	d := filepath.Join(dir, "line-test")
	if err := os.MkdirAll(d, 0o755); err != nil {
		return err
	}
	for k, who := range []string{"林小滿", "Amy Chen", "阿樂🌷", "周 杰森", "許乃文"} {
		var at []time.Time
		var ms [][2]string
		say := func(t time.Time, w, s string) { at, ms = append(at, t), append(ms, [2]string{w, s}) }
		for i := range 90 {
			t := time.Date(2025, 9, 1+i, 19+k%3, 5*k, 0, 0, time.Local)
			say(t, who, asks[(i+k)%len(asks)]+ends[i%len(ends)])
			say(t, LineMe, mine[(i*7+k)%len(mine)]+ends[(i/3+k)%len(ends)])
			if i%3 == 0 {
				say(t.Add(time.Minute), LineMe, "哈哈")
				say(t.Add(time.Minute), LineMe, "哈哈") // 同一分鐘說兩次一樣的
			}
			say(t.Add(2*time.Minute), who, adds[(i*5+k)%len(adds)])
			say(t.Add(3*time.Minute), LineMe, mine[(i*5+k+1)%len(mine)])
			switch i % 9 {
			case 1:
				say(t.Add(4*time.Minute), who, "[貼圖]")
			case 3:
				say(t.Add(5*time.Minute), LineMe, "通話時間 3:12")
			case 5:
				say(t.Add(5*time.Minute), who, "未接來電")
			case 7:
				say(t.Add(6*time.Minute), "", who+"已收回訊息")
			}
		}
		if err := os.WriteFile(filepath.Join(d, "[LINE]與"+who+"的聊天.txt"), []byte(LineFile("[LINE] 與"+who+"的聊天記錄", at, ms)), 0o644); err != nil {
			return err
		}
	}
	var at []time.Time
	var ms [][2]string
	for i := range 40 {
		t := time.Date(2025, 10, 1+i, 21, 0, 0, 0, time.Local)
		for j, m := range [][2]string{{"林小滿", asks[i%len(asks)]}, {"何必問", adds[i%len(adds)]}, {LineMe, mine[i%len(mine)]}} {
			at, ms = append(at, t.Add(time.Duration(j)*time.Minute)), append(ms, m)
		}
	}
	return os.WriteFile(filepath.Join(d, "[LINE]羽球團的聊天.txt"), []byte(LineFile("[LINE] 羽球團的聊天記錄", at, ms)), 0o644)
}

// BigLine 是 n 行的一份檔案，拿來量速度。
func BigLine(n int) string {
	at, ms := make([]time.Time, n), make([][2]string, n)
	for i := range n {
		at[i] = time.Date(2020, 1, 1, 8, 0, 0, 0, time.Local).Add(time.Duration(i) * 7 * time.Minute)
		ms[i] = [2]string{[]string{"林小滿", LineMe}[i%2], fmt.Sprintf("%s %d", asks[i%len(asks)], i)}
	}
	return LineFile("[LINE] 與林小滿的聊天記錄", at, ms)
}
