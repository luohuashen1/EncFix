package engine

import (
	"fmt"
	"io"
)

// WriteReport 输出 UTF-8 文本报告（无 BOM），供 CLI/GUI 落盘。
func WriteReport(w io.Writer, r *Report) error {
	if r == nil {
		return fmt.Errorf("报告为空")
	}
	converted, noChange, copied, failed, skipped := r.Counts()
	total := len(r.Results)
	state := "完成"
	if r.Cancelled {
		state = "已停止（输出不完整）"
	}
	lines := []string{
		"EncFix 编码统一工具 转换报告",
		"======================================",
		fmt.Sprintf("状态:          %s", state),
		fmt.Sprintf("源目录:        %s", r.SrcDir),
		fmt.Sprintf("实际输出目录:  %s", r.OutDir),
		fmt.Sprintf("目标编码:      %s", r.Target.String()),
		fmt.Sprintf("开始时间:      %s", r.StartedAt.Format("2006-01-02 15:04:05")),
		"--------------------------------------",
		fmt.Sprintf("文件总数:      %d", total),
		fmt.Sprintf("已转换:        %d", converted),
		fmt.Sprintf("无需转换:      %d", noChange),
		fmt.Sprintf("原样复制:      %d", copied),
		fmt.Sprintf("转换失败:      %d", failed),
		fmt.Sprintf("跳过:          %d", skipped),
		"--------------------------------------",
		"文件清单（相对源目录路径）：",
	}
	for _, l := range lines {
		if _, err := fmt.Fprintln(w, l); err != nil {
			return err
		}
	}
	for _, res := range r.Results {
		line := fmt.Sprintf("[%s]\t%s", res.Category, res.RelPath)
		switch res.Category {
		case CatConverted:
			line += fmt.Sprintf("\t%s -> %s", res.SrcEnc.String(), r.Target.String())
		case CatCopied, CatFailed, CatNoChange:
			line += "\t" + res.SrcEnc.String()
		case CatSkipped:
			line += "\t目录"
		}
		if res.Note != "" {
			line += "\t备注: " + res.Note
		}
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	return nil
}
