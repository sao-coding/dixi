package tonetest

import (
	"os"
	"time"
)

// 假資料都是照台灣的作息寫的：半夜的宵夜頻道、幾點最常說話。測試的機器在別的時區時，
// 「半夜」會變成下午，所以有用到假資料的測試一律當作在台灣。
func init() { time.Local = time.FixedZone("Asia/Taipei", 8*3600) }

// Within 是測速度用的上限。GitHub 的機器比較慢，又跟別人共用，放寬成三倍。
func Within(d time.Duration) time.Duration {
	if os.Getenv("CI") != "" {
		return 3 * d
	}
	return d
}
