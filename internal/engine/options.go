package engine

import (
	"strings"

	"encfix/internal/clangfmt"
	"encfix/internal/encodingx"
)

type Options struct {
	SrcDir        string
	DesiredOutDir string
	Target        encodingx.Encoding
	SkipDirNames  []string
	TextExts      []string
	Cancel        <-chan struct{}
	// InPlace 为 true 时原地转换：先完整备份源工程到同级备份目录，再只改写
	// 需要转换的白名单文本文件；忽略 DesiredOutDir。
	InPlace bool
	// Format 为 true 时，编码转换完成后按 .clang-format 格式化目标文件：
	// 输出目录模式格式化输出目录，原地模式格式化源目录。
	Format           bool
	FormatConfigFile string   // 用户指定的 .clang-format 文件（可选）
	FormatExePath    string   // 手动指定 clang-format 可执行文件（可选）
	FormatExts       []string // 格式化扩展名白名单（空=clangfmt.DefaultExts）
	// FormatProgress 可选：格式化阶段的实时进度回调。
	FormatProgress func(clangfmt.FileResult)
	// Progress 可选：整体进度回调（备份/转换/格式化阶段的总量与已完成数）。
	Progress func(Progress)
}

// DefaultSkipDirs 默认跳过的目录名（整棵子树不复制）。
var DefaultSkipDirs = []string{
	".git", ".svn", ".hg", "node_modules", "bin", "obj",
	"dist", "build", ".vs", ".idea", "__pycache__",
}

// DefaultTextExts 默认参与编码判定的扩展名白名单（全小写、带点）。
var DefaultTextExts = []string{
	".c", ".h", ".cpp", ".hpp", ".cxx", ".cc", ".cs", ".java",
	".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", ".vue", ".py",
	".go", ".rb", ".php", ".swift", ".kt", ".kts", ".rs", ".lua",
	".sh", ".bat", ".cmd", ".ps1", ".html", ".htm", ".css",
	".scss", ".less", ".xml", ".json", ".yml", ".yaml", ".ini",
	".cfg", ".conf", ".properties", ".toml", ".txt", ".md",
	".sql", ".proto", ".gradle", ".svelte",
}

func dirSet(names []string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[strings.ToLower(n)] = true
	}
	return m
}

func extSet(exts []string) map[string]bool {
	m := make(map[string]bool, len(exts))
	for _, e := range exts {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" {
			continue
		}
		if !strings.HasPrefix(e, ".") {
			e = "." + e
		}
		m[e] = true
	}
	return m
}
