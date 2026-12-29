package engine

import (
	"strings"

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
