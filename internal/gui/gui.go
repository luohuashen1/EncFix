package gui

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"

	"encfix/internal/clangfmt"
	"encfix/internal/encodingx"
	"encfix/internal/engine"
)

type app struct {
	mw           *walk.MainWindow
	srcEdit      *walk.LineEdit
	outEdit      *walk.LineEdit
	outBrowseBtn *walk.PushButton
	inPlaceChk   *walk.CheckBox
	targetBox    *walk.ComboBox
	skipEdit     *walk.TextEdit
	extEdit      *walk.TextEdit
	formatChk    *walk.CheckBox
	styleEdit    *walk.LineEdit
	fmtExtEdit   *walk.TextEdit
	logEdit      *walk.TextEdit
	status       *walk.Label
	progressBar  *walk.ProgressBar
	progressPct  *walk.Label
	startBtn     *walk.PushButton
	formatBtn    *walk.PushButton
	stopBtn      *walk.PushButton
	exportBtn    *walk.PushButton

	stopCh chan struct{}
	rep    *engine.Report
}

func Run() {
	a := &app{}
	if err := a.build(); err != nil {
		walk.MsgBox(nil, "编码统一工具", "启动失败: "+err.Error(), walk.MsgBoxIconError)
		os.Exit(1)
	}
	a.mw.Run()
}

func (a *app) build() error {
	targetItems := []string{"UTF-8（默认，无 BOM）", "GBK / GB2312"}
	skipText := strings.Join(engine.DefaultSkipDirs, "\r\n")
	extText := strings.Join(engine.DefaultTextExts, "\r\n")
	fmtExtText := strings.Join(clangfmt.DefaultExts, "\r\n")

	if err := (MainWindow{
		AssignTo: &a.mw,
		Title:    "编码统一工具",
		MinSize:  Size{Width: 760, Height: 840},
		Layout:   VBox{MarginsZero: false},
		Children: []Widget{
			GroupBox{
				Title:  "路径",
				Layout: Grid{Columns: 3},
				Children: []Widget{
					Label{Text: "源工程目录:"},
					LineEdit{AssignTo: &a.srcEdit},
					PushButton{Text: "浏览…", OnClicked: a.browseSrc},
					Label{Text: "输出目录(可留空，默认同级):"},
					LineEdit{AssignTo: &a.outEdit},
					PushButton{AssignTo: &a.outBrowseBtn, Text: "浏览…", OnClicked: a.browseOut},
					CheckBox{
						AssignTo:         &a.inPlaceChk,
						Text:             "原地转换（先自动备份原工程，再修改源文件）",
						ColumnSpan:       3,
						OnCheckedChanged: a.onInPlaceChanged,
					},
				},
			},
			GroupBox{
				Title:  "目标编码",
				Layout: HBox{},
				Children: []Widget{
					ComboBox{
						AssignTo:     &a.targetBox,
						Model:        targetItems,
						CurrentIndex: 0,
					},
					Label{Text: "（目标为 GBK/GB2312 时，无法表示的字符将保留原文件并记入报告）"},
				},
			},
			GroupBox{
				Title:  "规则（可编辑：每行一项）",
				Layout: Grid{Columns: 2},
				Children: []Widget{
					Label{Text: "跳过目录:"},
					Label{Text: "扩展名白名单（参与编码转换）:"},
					TextEdit{AssignTo: &a.skipEdit, Text: skipText, MinSize: Size{Width: 340, Height: 90}, VScroll: true},
					TextEdit{AssignTo: &a.extEdit, Text: extText, MinSize: Size{Width: 340, Height: 90}, VScroll: true},
					PushButton{Text: "重置默认", OnClicked: func() { a.skipEdit.SetText(skipText) }},
					PushButton{Text: "重置默认", OnClicked: func() { a.extEdit.SetText(extText) }},
				},
			},
			GroupBox{
				Title:  "格式化（按 .clang-format，可选）",
				Layout: Grid{Columns: 3},
				Children: []Widget{
					CheckBox{
						AssignTo:   &a.formatChk,
						Text:       "转换后按 .clang-format 格式化（先转换编码，再格式化目标文件）",
						ColumnSpan: 3,
					},
					Label{Text: "配置文件(.clang-format，留空=工程目录查找，否则内置默认):"},
					LineEdit{AssignTo: &a.styleEdit},
					PushButton{Text: "浏览…", OnClicked: a.browseStyle},
					Label{Text: "格式化扩展名（每行一项）:"},
					TextEdit{AssignTo: &a.fmtExtEdit, Text: fmtExtText, MinSize: Size{Width: 340, Height: 70}, VScroll: true},
					PushButton{Text: "重置默认", OnClicked: func() { a.fmtExtEdit.SetText(fmtExtText) }},
				},
			},
			Composite{
				Layout: HBox{},
				Children: []Widget{
					PushButton{AssignTo: &a.startBtn, Text: "开始转换", OnClicked: a.start},
					PushButton{AssignTo: &a.formatBtn, Text: "仅格式化", OnClicked: a.formatOnly},
					PushButton{AssignTo: &a.stopBtn, Text: "停止", Enabled: false, OnClicked: a.stop},
					PushButton{AssignTo: &a.exportBtn, Text: "导出报告", Enabled: false, OnClicked: a.export},
					Label{AssignTo: &a.status, Text: "就绪"},
				},
			},
			Composite{
				Layout: HBox{},
				Children: []Widget{
					Label{Text: "进度:"},
					ProgressBar{AssignTo: &a.progressBar},
					Label{AssignTo: &a.progressPct, Text: "0%"},
				},
			},
			Label{Text: "处理日志（每文件一行）："},
			TextEdit{AssignTo: &a.logEdit, ReadOnly: true, VScroll: true, MinSize: Size{Width: 700, Height: 160}},
		},
	}).Create(); err != nil {
		return err
	}
	// 显式选中默认项（UTF-8），不依赖 property 初始化时序
	a.targetBox.SetCurrentIndex(0)
	return nil
}

func (a *app) browseSrc() { a.browseDir(a.srcEdit) }

func (a *app) browseOut() { a.browseDir(a.outEdit) }

func (a *app) browseDir(edit *walk.LineEdit) {
	dlg := new(walk.FileDialog)
	dlg.Title = "请选择目录"
	ok, err := dlg.ShowBrowseFolder(a.mw)
	if err != nil {
		walk.MsgBox(a.mw, "错误", err.Error(), walk.MsgBoxIconError)
		return
	}
	if ok {
		edit.SetText(dlg.FilePath)
	}
}

func (a *app) onInPlaceChanged() {
	enabled := !a.inPlaceChk.Checked()
	a.outEdit.SetEnabled(enabled)
	a.outBrowseBtn.SetEnabled(enabled)
}

func (a *app) browseStyle() {
	dlg := new(walk.FileDialog)
	dlg.Title = "选择 .clang-format 文件"
	dlg.Filter = "所有文件 (*.*)|*.*"
	ok, err := dlg.ShowOpen(a.mw)
	if err != nil {
		walk.MsgBox(a.mw, "错误", err.Error(), walk.MsgBoxIconError)
		return
	}
	if ok {
		a.styleEdit.SetText(dlg.FilePath)
	}
}

func formatResultLine(res clangfmt.FileResult) string {
	line := fmt.Sprintf("[%s]\t%s", res.Status, res.RelPath)
	if res.Note != "" {
		line += "\t" + res.Note
	}
	return line
}

func (a *app) targetEncoding() encodingx.Encoding {
	if a.targetBox.CurrentIndex() == 1 {
		return encodingx.GBK
	}
	return encodingx.UTF8
}

func (a *app) lines(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func (a *app) start() {
	src := strings.TrimSpace(a.srcEdit.Text())
	out := strings.TrimSpace(a.outEdit.Text())
	if src == "" {
		walk.MsgBox(a.mw, "提示", "请先选择源工程目录。输出目录可留空：默认输出到源工程同级的 <工程名>_<目标编码> 目录。", walk.MsgBoxIconInformation)
		return
	}
	if _, err := os.Stat(src); err != nil {
		walk.MsgBox(a.mw, "错误", "源目录不存在: "+src, walk.MsgBoxIconError)
		return
	}
	// 输出目录留空：由引擎自动落到源工程同级的默认目录，这里先算出来给用户看。
	// 原地转换模式下忽略输出目录，改由引擎先备份再修改源文件。
	inPlace := a.inPlaceChk.Checked()
	descOut := out
	if inPlace {
		descOut = "原地转换（先自动备份原工程）"
	} else if descOut == "" {
		descOut = engine.DefaultOutDir(src, a.targetEncoding())
	}
	a.stopCh = make(chan struct{})
	a.rep = nil
	a.exportBtn.SetEnabled(false)
	a.startBtn.SetEnabled(false)
	a.formatBtn.SetEnabled(false)
	a.stopBtn.SetEnabled(true)
	a.logEdit.SetText("")
	a.log("开始转换: " + src + " -> " + descOut)
	if !inPlace && out == "" {
		a.log("输出目录为空，默认使用同级目录（同名非空时自动加 _1/_2）")
	}
	if a.formatChk.Checked() {
		a.log("转换完成后将按 .clang-format 格式化目标文件")
	}
	a.resetProgress()
	a.status.SetText("正在处理…")

	opts := engine.Options{
		SrcDir:           src,
		DesiredOutDir:    out,
		Target:           a.targetEncoding(),
		SkipDirNames:     a.lines(a.skipEdit.Text()),
		TextExts:         a.lines(a.extEdit.Text()),
		Cancel:           a.stopCh,
		InPlace:          inPlace,
		Format:           a.formatChk.Checked(),
		FormatConfigFile: strings.TrimSpace(a.styleEdit.Text()),
		FormatExts:       a.lines(a.fmtExtEdit.Text()),
		FormatProgress: func(res clangfmt.FileResult) {
			a.appendLog(formatResultLine(res))
		},
		Progress: a.updateProgress,
	}
	go func() {
		rep, err := engine.Run(opts, func(res engine.FileResult) {
			line := fmt.Sprintf("[%s]\t%s", res.Category, res.RelPath)
			if res.Category == engine.CatConverted {
				line += fmt.Sprintf("\t%s -> %s", res.SrcEnc.String(), opts.Target.String())
			}
			if res.Note != "" {
				line += "\t" + res.Note
			}
			a.appendLog(line)
		})
		a.mw.Synchronize(func() {
			a.startBtn.SetEnabled(true)
			a.formatBtn.SetEnabled(true)
			a.stopBtn.SetEnabled(false)
			if err != nil {
				a.status.SetText("出错")
				a.failProgress()
				a.log("错误: " + err.Error())
				walk.MsgBox(a.mw, "错误", err.Error(), walk.MsgBoxIconError)
				return
			}
			a.rep = rep
			a.exportBtn.SetEnabled(true)
			converted, noChange, copied, failed, skipped := rep.Counts()
			state := "完成"
			if rep.Cancelled {
				state = "已停止（输出不完整）"
			}
			a.status.SetText(state)
			a.finishProgress(rep.Cancelled)
			if rep.InPlace {
				a.log(fmt.Sprintf("%s。原地转换（已备份原工程），备份目录: %s", state, rep.BackupDir))
			} else {
				a.log(fmt.Sprintf("%s。实际输出目录: %s", state, rep.OutDir))
			}
			a.log(fmt.Sprintf("统计: 已转换 %d | 无需转换 %d | 原样复制 %d | 转换失败 %d | 跳过 %d",
				converted, noChange, copied, failed, skipped))
			var fmtSummary string
			if rep.Format != nil {
				ff, fu, fx := rep.Format.Counts()
				fmtSummary = fmt.Sprintf("格式化: 已格式化 %d | 无需格式化 %d | 格式化失败 %d（风格来源：%s）",
					ff, fu, fx, rep.Format.StyleSource)
				a.log(fmtSummary)
			}
			if rep.InPlace {
				walk.MsgBox(a.mw, "完成", fmt.Sprintf(
					"%s\n\n原地转换（已备份原工程）\n备份目录: %s\n已转换: %d\n无需转换: %d\n原样复制: %d\n转换失败: %d\n跳过: %d\n%s",
					state, rep.BackupDir, converted, noChange, copied, failed, skipped, fmtSummary),
					walk.MsgBoxIconInformation)
			} else {
				walk.MsgBox(a.mw, "完成", fmt.Sprintf(
					"%s\n\n实际输出目录: %s\n已转换: %d\n无需转换: %d\n原样复制: %d\n转换失败: %d\n跳过: %d\n%s",
					state, rep.OutDir, converted, noChange, copied, failed, skipped, fmtSummary),
					walk.MsgBoxIconInformation)
			}
		})
	}()
}

// formatOnly 独立「仅格式化」：先完整备份源工程，再原地按 .clang-format 格式化。
func (a *app) formatOnly() {
	src := strings.TrimSpace(a.srcEdit.Text())
	if src == "" {
		walk.MsgBox(a.mw, "提示", "请先选择源工程目录。", walk.MsgBoxIconInformation)
		return
	}
	if _, err := os.Stat(src); err != nil {
		walk.MsgBox(a.mw, "错误", "源目录不存在: "+src, walk.MsgBoxIconError)
		return
	}
	a.stopCh = make(chan struct{})
	a.rep = nil
	a.exportBtn.SetEnabled(false)
	a.startBtn.SetEnabled(false)
	a.formatBtn.SetEnabled(false)
	a.stopBtn.SetEnabled(true)
	a.logEdit.SetText("")
	a.log("开始仅格式化: " + src + "（先自动备份原工程）")
	a.resetProgress()
	a.status.SetText("正在处理…")

	opts := engine.FormatOptions{
		SrcDir:           src,
		SkipDirNames:     a.lines(a.skipEdit.Text()),
		FormatConfigFile: strings.TrimSpace(a.styleEdit.Text()),
		FormatExts:       a.lines(a.fmtExtEdit.Text()),
		Cancel:           a.stopCh,
		Progress:         a.updateProgress,
	}
	go func() {
		rep, err := engine.RunFormat(opts, func(res clangfmt.FileResult) {
			a.appendLog(formatResultLine(res))
		})
		a.mw.Synchronize(func() {
			a.startBtn.SetEnabled(true)
			a.formatBtn.SetEnabled(true)
			a.stopBtn.SetEnabled(false)
			if err != nil {
				a.status.SetText("出错")
				a.failProgress()
				a.log("错误: " + err.Error())
				walk.MsgBox(a.mw, "错误", err.Error(), walk.MsgBoxIconError)
				return
			}
			a.rep = rep
			a.exportBtn.SetEnabled(true)
			state := "完成"
			if rep.Cancelled {
				state = "已停止（输出不完整）"
			}
			ff, fu, fx := rep.Format.Counts()
			a.status.SetText(state)
			a.finishProgress(rep.Cancelled)
			a.log(fmt.Sprintf("%s。仅格式化（已备份原工程），备份目录: %s", state, rep.BackupDir))
			a.log(fmt.Sprintf("统计: 已格式化 %d | 无需格式化 %d | 格式化失败 %d（风格来源：%s）",
				ff, fu, fx, rep.Format.StyleSource))
			walk.MsgBox(a.mw, "完成", fmt.Sprintf(
				"%s\n\n仅格式化（已备份原工程）\n备份目录: %s\n已格式化: %d\n无需格式化: %d\n格式化失败: %d",
				state, rep.BackupDir, ff, fu, fx),
				walk.MsgBoxIconInformation)
		})
	}()
}

func (a *app) stop() {
	select {
	case <-a.stopCh:
	default:
		close(a.stopCh)
	}
	a.stopBtn.SetEnabled(false)
}

func (a *app) appendLog(line string) {
	a.mw.Synchronize(func() { a.log(line) })
}

// resetProgress 在开始新任务前把进度条复位为 0%。
func (a *app) resetProgress() {
	_ = a.progressBar.SetMarqueeMode(false)
	a.progressBar.SetRange(0, 100)
	a.progressBar.SetValue(0)
	a.progressPct.SetText("0%")
}

// updateProgress 接收引擎上报的阶段进度并在界面线程刷新进度条。
// Total<=0 表示不确定进度（如备份阶段），使用滚动进度条。
func (a *app) updateProgress(p engine.Progress) {
	a.mw.Synchronize(func() {
		if p.Total <= 0 {
			_ = a.progressBar.SetMarqueeMode(true)
			a.progressPct.SetText("处理中")
			a.status.SetText(p.Stage + "中…")
			return
		}
		_ = a.progressBar.SetMarqueeMode(false)
		a.progressBar.SetRange(0, p.Total)
		a.progressBar.SetValue(p.Done)
		pct := p.Done * 100 / p.Total
		if pct > 100 {
			pct = 100
		}
		a.progressPct.SetText(fmt.Sprintf("%d%%", pct))
		a.status.SetText(fmt.Sprintf("%s中 %d/%d（%d%%）", p.Stage, p.Done, p.Total, pct))
	})
}

// finishProgress 在任务结束时停止滚动并显示 100% 或「已停止」。
func (a *app) finishProgress(cancelled bool) {
	_ = a.progressBar.SetMarqueeMode(false)
	if cancelled {
		a.progressPct.SetText("已停止")
		return
	}
	a.progressBar.SetRange(0, 100)
	a.progressBar.SetValue(100)
	a.progressPct.SetText("100%")
}

// failProgress 在任务出错时停止滚动并标记出错。
func (a *app) failProgress() {
	_ = a.progressBar.SetMarqueeMode(false)
	a.progressPct.SetText("出错")
}

func (a *app) log(line string) {
	a.logEdit.AppendText(fmt.Sprintf("%s  %s\r\n", time.Now().Format("15:04:05"), line))
}

func (a *app) export() {
	if a.rep == nil {
		return
	}
	// 选择报告输出目录，文件名自动生成：<工程目录名>_<年月日>_<时分秒>.md
	dlg := new(walk.FileDialog)
	dlg.Title = "选择报告保存目录"
	ok, err := dlg.ShowBrowseFolder(a.mw)
	if err != nil || !ok {
		return
	}
	reportPath, err := engine.ResolveReportPath(a.rep.SrcDir, dlg.FilePath, time.Now())
	if err != nil {
		walk.MsgBox(a.mw, "错误", "解析报告路径失败: "+err.Error(), walk.MsgBoxIconError)
		return
	}
	f, err := os.Create(reportPath)
	if err != nil {
		walk.MsgBox(a.mw, "错误", "创建报告文件失败: "+err.Error(), walk.MsgBoxIconError)
		return
	}
	defer f.Close()
	if err := engine.WriteReport(f, a.rep); err != nil {
		walk.MsgBox(a.mw, "错误", "写入报告失败: "+err.Error(), walk.MsgBoxIconError)
		return
	}
	a.log("报告已导出: " + reportPath)
}
