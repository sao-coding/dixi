package people

import (
	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/internal/tone"

	"github.com/egoist/mygo/ui"
)

// mateHours 在對象／群組／伺服器頁顯示跨年聊天時段變化（至少 2 年才顯示）。
func mateHours(a *app.App, p *tone.Person) {
	spec, ok := charts.PersonHoursSpec(p)
	if !ok {
		return
	}
	ui.Column().Children(func() {
		charts.DrawYearHoursSection(spec)
	})
}
