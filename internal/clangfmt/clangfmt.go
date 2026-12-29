package clangfmt

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"encfix/internal/fileutil"
)

//go:embed clang-format.exe
var embeddedExe []byte

//go:embed default.clang-format
var embeddedDefaultStyle []byte

// DefaultExts 默认参与格式化的扩展名（C/C++ 系）。
var DefaultExts = []string{
	".c", ".h", ".cc", ".cpp", ".cxx", ".hpp", ".hxx", ".cu", ".cuh",
	".m", ".mm", ".java", ".js", ".ts", ".cs", ".proto",
}

type StyleSource string

const (
	StyleSourceUser    StyleSource = "用户指定"
	StyleSourceProject StyleSource = "工程目录"
	StyleSourceBuiltin StyleSource = "内置默认"
)

type Status string

const (
	StatusFormatted Status = "已格式化"
	StatusUnchanged Status = "无需格式化"
	StatusFailed    Status = "格式化失败"
)

type FileResult struct {
	RelPath string
	Status  Status
	Note    string
}

// Counts 统计各类格式化结果数量。
func (r *Result) Counts() (formatted, unchanged, failed int) {
	for _, res := range r.Results {
		switch res.Status {
		case StatusFormatted:
			formatted++
		case StatusUnchanged:
			unchanged++
		case StatusFailed:
			failed++
		}
	}
	return formatted, unchanged, failed
}

type Result struct {
	Dir         string
	StyleSource StyleSource
	StyleFile   string // 实际使用的 .clang-format 路径；内置默认时为空
	Results     []FileResult
	Cancelled   bool
	StartedAt   time.Time
}

type Options struct {
	Dir        string   // 要格式化的目录
	StyleDir   string   // 查找工程 .clang-format 的目录；空=Dir
	ConfigFile string   // 用户指定的 .clang-format 文件（可选）
	ExePath    string   // 手动指定 clang-format.exe（可选，空=内置）
	Exts       []string // 格式化扩展名白名单；空=DefaultExts
	SkipDirs   []string // 跳过的目录名（不区分大小写）
	Cancel     <-chan struct{}
}

func cancelled(c <-chan struct{}) bool {
	if c == nil {
		return false
	}
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// normalizeExts 规范化格式化扩展名集合；空列表使用默认扩展名。
func normalizeExts(exts []string) map[string]bool {
	if len(exts) == 0 {
		exts = DefaultExts
	}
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

// normalizeSkipDirs 规范化跳过目录名集合（不区分大小写）。
func normalizeSkipDirs(dirs []string) map[string]bool {
	m := make(map[string]bool, len(dirs))
	for _, s := range dirs {
		s = strings.ToLower(strings.TrimSpace(s))
		if s != "" {
			m[s] = true
		}
	}
	return m
}

// CountFiles 预扫描 dir，统计按给定扩展名与跳过目录将被格式化的文件数，
// 用于进度条等进度显示；不会修改任何文件。
func CountFiles(dir string, exts, skipDirs []string) int {
	dir = filepath.Clean(dir)
	extSet := normalizeExts(exts)
	skipSet := normalizeSkipDirs(skipDirs)
	total := 0
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path == dir {
				return nil
			}
			if skipSet[strings.ToLower(d.Name())] {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if extSet[strings.ToLower(filepath.Ext(path))] {
			total++
		}
		return nil
	})
	return total
}

// Format 对 opts.Dir 下匹配扩展名的文件按 .clang-format 原地格式化。
// 单个文件格式化失败会记为「格式化失败」并保持原文件不动，不中断其余文件。
func Format(opts Options, progress func(FileResult)) (*Result, error) {
	if progress == nil {
		progress = func(FileResult) {}
	}
	if strings.TrimSpace(opts.Dir) == "" {
		return nil, errors.New("格式化目录不能为空")
	}
	dirAbs, err := filepath.Abs(opts.Dir)
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(dirAbs)
	if err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("格式化目录无效: %v", opts.Dir)
	}

	// 临时目录：需要解包内置 exe / 内置默认风格时创建。
	var tmpDir string
	ensureTmpDir := func() (string, error) {
		if tmpDir != "" {
			return tmpDir, nil
		}
		d, err := os.MkdirTemp("", "encfix-clangfmt-")
		if err != nil {
			return "", err
		}
		tmpDir = d
		return tmpDir, nil
	}
	defer func() {
		if tmpDir != "" {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	// 解析 clang-format 可执行文件
	exePath := strings.TrimSpace(opts.ExePath)
	if exePath != "" {
		efi, err := os.Stat(exePath)
		if err != nil || efi.IsDir() {
			return nil, fmt.Errorf("clang-format 程序无效: %v", opts.ExePath)
		}
	} else {
		d, err := ensureTmpDir()
		if err != nil {
			return nil, err
		}
		exePath = filepath.Join(d, "clang-format.exe")
		if err := os.WriteFile(exePath, embeddedExe, 0o755); err != nil {
			return nil, fmt.Errorf("解包内置 clang-format 失败: %w", err)
		}
	}
	if out, err := newCommand(exePath, "--version").CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("clang-format 不可用: %s", msg)
	}

	// 解析风格配置：用户指定 > 工程目录 > 内置默认
	styleSource := StyleSourceBuiltin
	styleFile := ""
	if cfg := strings.TrimSpace(opts.ConfigFile); cfg != "" {
		abs, aerr := filepath.Abs(cfg)
		if aerr != nil {
			return nil, aerr
		}
		cfi, cerr := os.Stat(abs)
		if cerr != nil || cfi.IsDir() {
			return nil, fmt.Errorf("风格配置文件无效: %v", cfg)
		}
		styleSource = StyleSourceUser
		styleFile = abs
	}
	if styleFile == "" {
		styleDir := opts.StyleDir
		if styleDir == "" {
			styleDir = dirAbs
		}
		for _, name := range []string{".clang-format", "_clang-format"} {
			cand := filepath.Join(styleDir, name)
			if cfi, cerr := os.Stat(cand); cerr == nil && !cfi.IsDir() {
				styleSource = StyleSourceProject
				styleFile = cand
				break
			}
		}
	}
	stylePath := styleFile // 传给 clang-format --style=file: 的实际文件路径
	if styleFile == "" {
		d, terr := ensureTmpDir()
		if terr != nil {
			return nil, terr
		}
		stylePath = filepath.Join(d, "default.clang-format")
		if werr := os.WriteFile(stylePath, embeddedDefaultStyle, 0o644); werr != nil {
			return nil, fmt.Errorf("解包内置默认风格失败: %w", werr)
		}
	}

	extSet := normalizeExts(opts.Exts)
	skipSet := normalizeSkipDirs(opts.SkipDirs)

	res := &Result{
		Dir:         dirAbs,
		StyleSource: styleSource,
		StyleFile:   styleFile,
		StartedAt:   time.Now(),
	}
	emit := func(r FileResult) {
		res.Results = append(res.Results, r)
		progress(r)
	}

	styleArg := "--style=file:" + stylePath
	err = filepath.WalkDir(dirAbs, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				if rel, rerr := filepath.Rel(dirAbs, path); rerr == nil {
					emit(FileResult{RelPath: rel, Status: StatusFailed, Note: "读取目录失败: " + err.Error()})
				}
				return filepath.SkipDir
			}
			return nil
		}
		if cancelled(opts.Cancel) {
			res.Cancelled = true
			return fs.SkipAll
		}
		rel, rerr := filepath.Rel(dirAbs, path)
		if rerr != nil {
			return nil
		}
		if d.IsDir() {
			if rel == "." {
				return nil
			}
			if skipSet[strings.ToLower(d.Name())] {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if !extSet[strings.ToLower(filepath.Ext(path))] {
			return nil
		}
		formatFile(exePath, styleArg, path, rel, emit)
		return nil
	})
	if err != nil && !errors.Is(err, fs.SkipAll) {
		return nil, fmt.Errorf("遍历格式化目录失败: %w", err)
	}
	return res, nil
}

func formatFile(exePath, styleArg, path, rel string, emit func(FileResult)) {
	orig, err := os.ReadFile(path)
	if err != nil {
		emit(FileResult{RelPath: rel, Status: StatusFailed, Note: "读取失败: " + err.Error()})
		return
	}
	var stdout, stderr bytes.Buffer
	cmd := newCommand(exePath, styleArg, path)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		note := strings.TrimSpace(stderr.String())
		if note == "" {
			note = err.Error()
		}
		emit(FileResult{RelPath: rel, Status: StatusFailed, Note: note})
		return
	}
	out := stdout.Bytes()
	if bytes.Equal(out, orig) {
		emit(FileResult{RelPath: rel, Status: StatusUnchanged})
		return
	}
	if err := fileutil.ReplaceFile(path, out); err != nil {
		emit(FileResult{RelPath: rel, Status: StatusFailed, Note: "写入失败: " + err.Error()})
		return
	}
	emit(FileResult{RelPath: rel, Status: StatusFormatted})
}
