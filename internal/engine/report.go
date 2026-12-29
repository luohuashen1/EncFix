package engine

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// projectBaseName 返回源工程目录的末级目录名（工程文件夹名）；源为空或为根时给默认名。
func projectBaseName(srcDir string) string {
	name := filepath.Base(filepath.Clean(srcDir))
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == string(filepath.Separator) {
		return "工程"
	}
	return name
}

// ResolveReportPath 在 reportDir 目录下生成报告文件路径：
// 文件名 = <源工程目录名>_<YYYYMMDD>_<HHMMSS>.md；若同名文件已存在则依次尝试 _1、_2…
// 后缀，绝不覆盖既有文件。reportDir 不存在时会先创建。
func ResolveReportPath(srcDir, reportDir string, now time.Time) (string, error) {
	if strings.TrimSpace(reportDir) == "" {
		return "", fmt.Errorf("报告输出目录不能为空")
	}
	if err := os.MkdirAll(reportDir, 0o755); err != nil {
		return "", fmt.Errorf("创建报告输出目录失败: %w", err)
	}
	base := projectBaseName(srcDir)
	stem := fmt.Sprintf("%s_%s", base, now.Format("20060102_150405"))
	for i := 0; ; i++ {
		name := stem + ".md"
		if i > 0 {
			name = fmt.Sprintf("%s_%d.md", stem, i)
		}
		path := filepath.Join(reportDir, name)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return path, nil
		} else if err != nil {
			return "", err
		}
	}
}

// WriteReport 输出 Markdown 格式报告（UTF-8，无 BOM），供 CLI/GUI 落盘。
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
	write := func(lines ...string) error {
		for _, l := range lines {
			if _, err := fmt.Fprintln(w, l); err != nil {
				return err
			}
		}
		return nil
	}

	title := "# EncFix 转换报告"
	if r.FormatOnly {
		title = "# EncFix 格式化报告"
	}
	if r.FormatOnly {
		if err := write(
			title, "",
			"- **状态：** "+state,
			"- **源目录：** `"+r.SrcDir+"`",
			"- **模式：** 仅格式化（已备份原工程）",
			"- **备份目录：** `"+r.BackupDir+"`",
			"- **开始时间：** "+r.StartedAt.Format("2006-01-02 15:04:05"),
			"",
		); err != nil {
			return err
		}
	} else {
		head := []string{
			title, "",
			"- **状态：** " + state,
			"- **源目录：** `" + r.SrcDir + "`",
		}
		if r.InPlace {
			head = append(head,
				"- **模式：** 原地转换（已备份原工程）",
				"- **备份目录：** `"+r.BackupDir+"`",
			)
		} else {
			head = append(head, "- **实际输出目录：** `"+r.OutDir+"`")
		}
		head = append(head,
			"- **目标编码：** `"+r.Target.String()+"`",
			"- **开始时间：** "+r.StartedAt.Format("2006-01-02 15:04:05"),
			"",
			"## 统计",
			"",
			"| 项目 | 数量 |",
			"| --- | ---: |",
			fmt.Sprintf("| 文件总数 | %d |", total),
			fmt.Sprintf("| 已转换 | %d |", converted),
			fmt.Sprintf("| 无需转换 | %d |", noChange),
			fmt.Sprintf("| 原样复制 | %d |", copied),
			fmt.Sprintf("| 转换失败 | %d |", failed),
			fmt.Sprintf("| 跳过 | %d |", skipped),
			"",
			"## 文件清单",
			"",
			"| 分类 | 文件 | 说明 |",
			"| --- | --- | --- |",
		)
		if err := write(head...); err != nil {
			return err
		}
		for _, res := range r.Results {
			var desc string
			switch res.Category {
			case CatConverted:
				desc = fmt.Sprintf("%s → %s", res.SrcEnc.String(), r.Target.String())
			case CatSkipped:
				desc = "目录"
			default:
				desc = res.SrcEnc.String()
			}
			if res.Note != "" {
				desc += "（" + res.Note + "）"
			}
			line := fmt.Sprintf("| %s | `%s` | %s |", res.Category, res.RelPath, mdSafe(desc))
			if _, err := fmt.Fprintln(w, line); err != nil {
				return err
			}
		}
	}

	if r.Format != nil {
		ff, fu, fx := r.Format.Counts()
		var section []string
		if !r.FormatOnly {
			// 转换报告的文件清单表格与格式化章节之间保留空行
			section = append(section, "")
		}
		section = append(section,
			"## 格式化",
			"",
			"- **风格来源：** " + string(r.Format.StyleSource),
		)
		if r.Format.StyleFile != "" {
			section = append(section, "- **配置文件：** `"+r.Format.StyleFile+"`")
		}
		section = append(section,
			"",
			"| 状态 | 数量 |",
			"| --- | ---: |",
			fmt.Sprintf("| 已格式化 | %d |", ff),
			fmt.Sprintf("| 无需格式化 | %d |", fu),
			fmt.Sprintf("| 格式化失败 | %d |", fx),
			"",
			"| 状态 | 文件 | 说明 |",
			"| --- | --- | --- |",
		)
		if err := write(section...); err != nil {
			return err
		}
		for _, fr := range r.Format.Results {
			note := fr.Note
			if note == "" {
				note = "-"
			}
			line := fmt.Sprintf("| %s | `%s` | %s |", fr.Status, fr.RelPath, mdSafe(note))
			if _, err := fmt.Fprintln(w, line); err != nil {
				return err
			}
		}
	}
	return nil
}

// mdSafe 转义 Markdown 表格单元格内的竖线字符，防止破坏表格结构。
func mdSafe(s string) string {
	return strings.ReplaceAll(s, "|", "\\|")
}
