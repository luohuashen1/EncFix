package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"encfix/internal/clangfmt"
	"encfix/internal/encodingx"
	"encfix/internal/engine"
)

func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		printUsage(stdout)
		return 0
	}
	switch args[0] {
	case "convert":
		return runConvert(args[1:], stdout, stderr)
	case "format":
		return runFormat(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "未知子命令: %s\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, `EncFix 编码统一工具
用法:
  encfix convert -src <源目录> [-out <输出目录> | -inplace] [-target utf-8|gbk|gb2312] [-report 报告输出目录] [-format] [-format-config <文件>] [-format-exe <路径>] [-format-ext .c,.h,...] [-add-ext .vue,.tsx] [-skip-dirs 目录名,...]
  encfix format -src <源目录> [-format-config <文件>] [-format-exe <路径>] [-format-ext .c,.h,...] [-skip-dirs 目录名,...] [-report 报告输出目录]

-out 省略时默认输出到源工程同级的 <工程名>_<目标编码> 目录（如 my_project_utf8）；
-inplace 原地转换：先完整备份源工程到同级 <工程名>_backup_<时间> 目录，再只改写需要转换的文件；-inplace 与 -out 不能同时使用。
-format 转换成功后按 .clang-format 格式化目标文件（输出目录模式格式化输出目录；原地模式格式化源目录）。
format 子命令：先完整备份源工程，再原地按 .clang-format 格式化（默认内置风格文件：工程目录 .clang-format > 内置默认）。
报告文件名自动生成为 <工程目录名>_<年月日>_<时分秒>.md；不带参数启动进入图形界面。`)
}

func runConvert(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("convert", flag.ContinueOnError)
	fs.SetOutput(stderr)
	src := fs.String("src", "", "源工程目录")
	out := fs.String("out", "", "期望输出目录(可选；省略时自动输出到源工程同级)")
	target := fs.String("target", "utf-8", "目标编码: utf-8|gbk|gb2312")
	report := fs.String("report", "", "报告输出目录(可选，文件名自动生成)")
	inplace := fs.Bool("inplace", false, "原地转换：先自动备份原工程，再修改源文件（与 -out 互斥）")
	format := fs.Bool("format", false, "转换成功后按 .clang-format 格式化目标文件")
	formatConfig := fs.String("format-config", "", "指定 .clang-format 文件(可选；缺省先查工程目录，再内置默认)")
	formatExe := fs.String("format-exe", "", "手动指定 clang-format 可执行文件(可选；缺省使用内置)")
	var formatExt, addExts, skipDirs multiFlag
	fs.Var(&formatExt, "format-ext", "格式化扩展名(逗号分隔，可重复；指定后覆盖默认 C/C++ 系列表)")
	fs.Var(&addExts, "add-ext", "追加白名单扩展名(逗号分隔，可重复)")
	fs.Var(&skipDirs, "skip-dirs", "追加跳过目录名(逗号分隔，可重复)")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	tgt, ok := parseTarget(*target)
	if !ok {
		fmt.Fprintf(stderr, "无效的目标编码: %s（可选 utf-8 / gbk / gb2312）\n", *target)
		return 2
	}
	if strings.TrimSpace(*src) == "" {
		fmt.Fprintln(stderr, "必须提供 -src 参数（-out 可省略：默认输出到源工程同级的 <工程名>_<目标编码> 目录）")
		return 2
	}
	if *inplace && strings.TrimSpace(*out) != "" {
		fmt.Fprintln(stderr, "错误: -inplace 与 -out 不能同时使用")
		return 2
	}

	exts := append([]string{}, engine.DefaultTextExts...)
	exts = append(exts, addExts.split()...)
	skips := append([]string{}, engine.DefaultSkipDirs...)
	skips = append(skips, skipDirs.split()...)

	opts := engine.Options{
		SrcDir:           *src,
		DesiredOutDir:    *out,
		Target:           tgt,
		TextExts:         exts,
		SkipDirNames:     skips,
		InPlace:          *inplace,
		Format:           *format,
		FormatConfigFile: *formatConfig,
		FormatExePath:    *formatExe,
		FormatExts:       formatExt.split(),
		FormatProgress: func(res clangfmt.FileResult) {
			fmt.Fprintln(stdout, formatLine(res))
		},
	}
	rep, err := engine.Run(opts, func(res engine.FileResult) {
		line := fmt.Sprintf("[%s]\t%s", res.Category, res.RelPath)
		if res.Category == engine.CatConverted {
			line += fmt.Sprintf("\t%s -> %s", res.SrcEnc.String(), tgt.String())
		}
		if res.Note != "" {
			line += "\t" + res.Note
		}
		fmt.Fprintln(stdout, line)
	})
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return 1
	}

	converted, noChange, copied, failed, skipped := rep.Counts()
	if rep.InPlace {
		fmt.Fprintf(stdout, "\n原地转换（已备份原工程）\n备份目录: %s\n", rep.BackupDir)
	} else {
		fmt.Fprintf(stdout, "\n实际输出目录: %s\n", rep.OutDir)
	}
	if rep.Cancelled {
		fmt.Fprintln(stdout, "状态: 已停止（输出不完整）")
	}
	fmt.Fprintf(stdout, "统计: 已转换 %d | 无需转换 %d | 原样复制 %d | 转换失败 %d | 跳过 %d\n",
		converted, noChange, copied, failed, skipped)
	printFormatSummary(stdout, rep.Format)

	if *report != "" {
		reportPath, rerr := engine.ResolveReportPath(rep.SrcDir, *report, time.Now())
		if rerr != nil {
			fmt.Fprintf(stderr, "解析报告路径失败: %v\n", rerr)
			return 1
		}
		f, err := os.Create(reportPath)
		if err != nil {
			fmt.Fprintf(stderr, "写入报告失败: %v\n", err)
			return 1
		}
		defer f.Close()
		if err := engine.WriteReport(f, rep); err != nil {
			fmt.Fprintf(stderr, "写入报告失败: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "报告文件: %s\n", reportPath)
	}
	return 0
}

func formatLine(res clangfmt.FileResult) string {
	line := fmt.Sprintf("[%s]\t%s", res.Status, res.RelPath)
	if res.Note != "" {
		line += "\t" + res.Note
	}
	return line
}

func printFormatSummary(stdout io.Writer, fres *clangfmt.Result) {
	if fres == nil {
		return
	}
	ff, fu, fx := fres.Counts()
	fmt.Fprintf(stdout, "格式化: 已格式化 %d | 无需格式化 %d | 格式化失败 %d\n", ff, fu, fx)
	if fres.StyleFile != "" {
		fmt.Fprintf(stdout, "风格来源: %s（%s）\n", fres.StyleSource, fres.StyleFile)
	} else {
		fmt.Fprintf(stdout, "风格来源: %s\n", fres.StyleSource)
	}
}

func runFormat(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("format", flag.ContinueOnError)
	fs.SetOutput(stderr)
	src := fs.String("src", "", "源工程目录")
	report := fs.String("report", "", "报告输出目录(可选，文件名自动生成)")
	formatConfig := fs.String("format-config", "", "指定 .clang-format 文件(可选；缺省先查工程目录，再内置默认)")
	formatExe := fs.String("format-exe", "", "手动指定 clang-format 可执行文件(可选；缺省使用内置)")
	var formatExt, skipDirs multiFlag
	fs.Var(&formatExt, "format-ext", "格式化扩展名(逗号分隔，可重复；指定后覆盖默认 C/C++ 系列表)")
	fs.Var(&skipDirs, "skip-dirs", "追加跳过目录名(逗号分隔，可重复)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if strings.TrimSpace(*src) == "" {
		fmt.Fprintln(stderr, "必须提供 -src 参数")
		return 2
	}
	skips := append([]string{}, engine.DefaultSkipDirs...)
	skips = append(skips, skipDirs.split()...)

	rep, err := engine.RunFormat(engine.FormatOptions{
		SrcDir:           *src,
		SkipDirNames:     skips,
		FormatConfigFile: *formatConfig,
		FormatExePath:    *formatExe,
		FormatExts:       formatExt.split(),
	}, func(res clangfmt.FileResult) {
		fmt.Fprintln(stdout, formatLine(res))
	})
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "\n仅格式化（已备份原工程）\n备份目录: %s\n", rep.BackupDir)
	if rep.Cancelled {
		fmt.Fprintln(stdout, "状态: 已停止（输出不完整）")
	}
	printFormatSummary(stdout, rep.Format)

	if *report != "" {
		reportPath, rerr := engine.ResolveReportPath(rep.SrcDir, *report, time.Now())
		if rerr != nil {
			fmt.Fprintf(stderr, "解析报告路径失败: %v\n", rerr)
			return 1
		}
		f, ferr := os.Create(reportPath)
		if ferr != nil {
			fmt.Fprintf(stderr, "写入报告失败: %v\n", ferr)
			return 1
		}
		defer f.Close()
		if werr := engine.WriteReport(f, rep); werr != nil {
			fmt.Fprintf(stderr, "写入报告失败: %v\n", werr)
			return 1
		}
		fmt.Fprintf(stdout, "报告文件: %s\n", reportPath)
	}
	return 0
}

type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}
func (m multiFlag) split() []string {
	var out []string
	for _, item := range m {
		for _, part := range strings.Split(item, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

func parseTarget(s string) (encodingx.Encoding, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "utf-8", "utf8":
		return encodingx.UTF8, true
	case "gbk", "gb2312":
		return encodingx.GBK, true
	default:
		return encodingx.Unknown, false
	}
}
