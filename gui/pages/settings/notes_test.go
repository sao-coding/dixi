package settings

import "testing"

func TestPlainNotes(t *testing.T) {
	md := "## [0.2.0](https://github.com/sao-coding/dixi/compare/v0.1.1...v0.2.0) (2027-01-01)\n\n\n### Added\n\n* rebuild the voice twin ([#1](https://github.com/sao-coding/dixi/issues/1)) ([9484e2c](https://github.com/sao-coding/dixi/commit/9484e2c))\n- see [docs](https://x.y/z)\n"
	want := "0.2.0 (2027-01-01)\nAdded\n・rebuild the voice twin\n・see docs"
	if got := plainNotes(md); got != want {
		t.Errorf("得到\n%q\n應該是\n%q", got, want)
	}
}
