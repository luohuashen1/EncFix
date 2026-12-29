package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"encfix/internal/clangfmt"
	"encfix/internal/encodingx"
	"encfix/internal/fileutil"
)

type Category string

const (
	CatConverted Category = "已转换"
	CatNoChange  Category = "无需转换"
	CatCopied    Category = "原样复制"
	CatFailed    Category = "转换失败"
	CatSkipped   Category = "跳过"
)

type FileResult struct {
	RelPath  string
	Category Category
	SrcEnc   encodingx.Encoding
	Note     string
}

type Report struct {
	SrcDir    string
	OutDir    string
	Target    encodingx.Encoding
	Cancelled bool
	StartedAt time.Time
	Results   []FileResult
	// InPlace 为 true 表示原地转换；此时 BackupDir 是转换前生成的完整备份目录，
	// OutDir 等于源目录。
	InPlace   bool
	BackupDir string
	// FormatOnly 为 true 表示独立「仅格式化」模式（无编码转换）。
	FormatOnly bool
	// Format 为格式化阶段结果；nil 表示未执行格式化。
	Format *clangfmt.Result
}

func (r *Report) Counts() (converted, noChange, copied, failed, skipped int) {
	for _, res := range r.Results {
		switch res.Category {
		case CatConverted:
			converted++
		case CatNoChange:
			noChange++
		case CatCopied:
			copied++
		case CatFailed:
			failed++
		case CatSkipped:
			skipped++
		}
	}
	return converted, noChange, copied, failed, skipped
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

// Run 遍历 src 目录，把文本文件统一重编码为目标编码并镜像输出到新目录；
// 当 opts.InPlace 为 true 时先完整备份源工程，再原地只改写需要转换的文本文件。
func Run(opts Options, progress func(FileResult)) (*Report, error) {
	fi, err := os.Stat(opts.SrcDir)
	if err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("源目录无效: %v", opts.SrcDir)
	}
	target := opts.Target
	if target == encodingx.Unknown {
		target = encodingx.UTF8
	}
	srcAbs, _ := filepath.Abs(opts.SrcDir)
	skips := opts.SkipDirNames
	if len(skips) == 0 {
		skips = DefaultSkipDirs
	}
	exts := opts.TextExts
	if len(exts) == 0 {
		exts = DefaultTextExts
	}
	skipSet := dirSet(skips)
	whiteSet := extSet(exts)

	prog := opts.Progress
	if prog == nil {
		prog = func(Progress) {}
	}

	var outAbs string
	var rep *Report
	if opts.InPlace {
		// 先完整备份源工程，备份失败则不修改源工程。
		prog(Progress{Stage: StageBackup})
		backupDir, berr := backupSource(srcAbs, time.Now())
		if berr != nil {
			return nil, fmt.Errorf("备份原工程失败: %w", berr)
		}
		outAbs = srcAbs
		rep = &Report{
			SrcDir: srcAbs, OutDir: srcAbs, Target: target,
			StartedAt: time.Now(), InPlace: true, BackupDir: backupDir,
		}
	} else {
		// DesiredOutDir 为空时默认输出到源工程同级的 <工程名>_<目标编码> 目录。
		if strings.TrimSpace(opts.DesiredOutDir) == "" {
			opts.DesiredOutDir = DefaultOutDir(opts.SrcDir, target)
		}
		out, oerr := ResolveOutDir(opts.DesiredOutDir)
		if oerr != nil {
			return nil, fmt.Errorf("解析输出目录失败: %w", oerr)
		}
		outAbs, _ = filepath.Abs(out)
		if outAbs == srcAbs || isInside(srcAbs, outAbs) {
			return nil, fmt.Errorf("输出目录不能位于源目录内: %s", out)
		}
		// 前置创建输出根目录：若创建失败（ACL 拒绝、磁盘满等），作为致命错误返回，
		// 而不是等到逐文件写入时才以单文件失败形式静默暴露。
		if err := os.MkdirAll(outAbs, 0o755); err != nil {
			return nil, fmt.Errorf("创建输出目录失败: %w", err)
		}
		rep = &Report{SrcDir: srcAbs, OutDir: outAbs, Target: target, StartedAt: time.Now()}
	}

	if progress == nil {
		progress = func(FileResult) {}
	}

	// 预扫描统计转换阶段条目总数，用于进度条显示。
	total := countConvertItems(srcAbs, whiteSet, skipSet, opts.InPlace)
	done := 0
	prog(Progress{Stage: StageConvert, Done: 0, Total: total})
	emit := func(res FileResult) {
		rep.Results = append(rep.Results, res)
		progress(res)
		done++
		if done > total {
			total = done
		}
		prog(Progress{Stage: StageConvert, Done: done, Total: total})
	}

	err = filepath.WalkDir(srcAbs, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				if rel, rerr := filepath.Rel(srcAbs, path); rerr == nil {
					emit(FileResult{RelPath: rel, Category: CatFailed, Note: "读取目录失败: " + err.Error()})
				}
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(srcAbs, path)
		if rerr != nil {
			return nil
		}
		if cancelled(opts.Cancel) {
			rep.Cancelled = true
			return fs.SkipAll
		}
		if d.IsDir() {
			if rel == "." {
				return nil
			}
			if skipSet[strings.ToLower(d.Name())] {
				emit(FileResult{RelPath: rel, Category: CatSkipped})
				return filepath.SkipDir
			}
			return nil
		}
		if opts.InPlace {
			processFileInPlace(path, rel, whiteSet, target, emit)
		} else {
			processFile(path, rel, outAbs, whiteSet, target, emit)
		}
		return nil
	})
	if err != nil && !errors.Is(err, fs.SkipAll) {
		return nil, fmt.Errorf("遍历源目录失败: %w", err)
	}
	// 编码转换完成后（且未被取消）执行可选格式化；原地模式格式化源目录（已有备份），
	// 输出目录模式格式化输出目录。
	if opts.Format && !rep.Cancelled {
		targetDir := outAbs
		if opts.InPlace {
			targetDir = srcAbs
		}
		fmtTotal := clangfmt.CountFiles(targetDir, opts.FormatExts, skips)
		fmtDone := 0
		prog(Progress{Stage: StageFormat, Done: 0, Total: fmtTotal})
		fres, ferr := clangfmt.Format(clangfmt.Options{
			Dir:        targetDir,
			StyleDir:   srcAbs,
			ConfigFile: opts.FormatConfigFile,
			ExePath:    opts.FormatExePath,
			Exts:       opts.FormatExts,
			SkipDirs:   skips,
			Cancel:     opts.Cancel,
		}, func(res clangfmt.FileResult) {
			if opts.FormatProgress != nil {
				opts.FormatProgress(res)
			}
			fmtDone++
			if fmtDone > fmtTotal {
				fmtTotal = fmtDone
			}
			prog(Progress{Stage: StageFormat, Done: fmtDone, Total: fmtTotal})
		})
		if ferr != nil {
			return nil, fmt.Errorf("格式化失败: %w", ferr)
		}
		rep.Format = fres
		if fres.Cancelled {
			rep.Cancelled = true
		}
	}
	return rep, nil
}

func isInside(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func processFile(path, rel, outDir string, whiteSet map[string]bool, target encodingx.Encoding, emit func(FileResult)) {
	dst := filepath.Join(outDir, rel)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		emit(FileResult{RelPath: rel, Category: CatFailed, Note: "创建输出目录失败: " + err.Error()})
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		emit(FileResult{RelPath: rel, Category: CatFailed, Note: "读取失败: " + err.Error()})
		return
	}
	ext := strings.ToLower(filepath.Ext(path))
	if !whiteSet[ext] {
		writeRaw(dst, data, rel, CatCopied, encodingx.Unknown, "", emit)
		return
	}

	src := encodingx.Detect(data)
	switch src {
	case encodingx.ASCII:
		writeRaw(dst, data, rel, CatNoChange, src, "", emit)
	case encodingx.Unknown:
		writeRaw(dst, data, rel, CatCopied, src, "", emit)
	default:
		if (src == encodingx.GBK && target == encodingx.GBK) ||
			(src == encodingx.UTF8 && target == encodingx.UTF8) {
			writeRaw(dst, data, rel, CatNoChange, src, "", emit)
			return
		}
		out, cerr := encodingx.Convert(data, src, target)
		if cerr != nil {
			if errors.Is(cerr, encodingx.ErrUnrepresentable) {
				writeRaw(dst, data, rel, CatFailed, src, "目标编码无法表示部分字符，保留原文件", emit)
			} else {
				writeRaw(dst, data, rel, CatCopied, src, "转换失败: "+cerr.Error(), emit)
			}
			return
		}
		cat := CatConverted
		if string(out) == string(data) {
			cat = CatNoChange
		}
		if err := os.WriteFile(dst, out, 0o644); err != nil {
			emit(FileResult{RelPath: rel, Category: CatFailed, Note: "写入失败: " + err.Error()})
			return
		}
		emit(FileResult{RelPath: rel, Category: cat, SrcEnc: src})
	}
}

func writeRaw(dst string, data []byte, rel string, cat Category, src encodingx.Encoding, note string, emit func(FileResult)) {
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		emit(FileResult{RelPath: rel, Category: CatFailed, Note: "写入失败: " + err.Error()})
		return
	}
	emit(FileResult{RelPath: rel, Category: cat, SrcEnc: src, Note: note})
}

// processFileInPlace 原地转换单个文件：仅改写白名单内、需要转换的文本文件。
// 已是目标编码/ASCII/无法识别编码/转换失败的文件保持原样；白名单外文件直接
// 跳过且不进报告。
func processFileInPlace(path, rel string, whiteSet map[string]bool, target encodingx.Encoding, emit func(FileResult)) {
	ext := strings.ToLower(filepath.Ext(path))
	if !whiteSet[ext] {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		emit(FileResult{RelPath: rel, Category: CatFailed, Note: "读取失败: " + err.Error()})
		return
	}
	src := encodingx.Detect(data)
	switch src {
	case encodingx.ASCII:
		emit(FileResult{RelPath: rel, Category: CatNoChange, SrcEnc: src})
	case encodingx.Unknown:
		emit(FileResult{RelPath: rel, Category: CatNoChange, SrcEnc: src, Note: "无法识别编码，未改动"})
	default:
		if (src == encodingx.GBK && target == encodingx.GBK) ||
			(src == encodingx.UTF8 && target == encodingx.UTF8) {
			emit(FileResult{RelPath: rel, Category: CatNoChange, SrcEnc: src})
			return
		}
		out, cerr := encodingx.Convert(data, src, target)
		if cerr != nil {
			if errors.Is(cerr, encodingx.ErrUnrepresentable) {
				emit(FileResult{RelPath: rel, Category: CatFailed, SrcEnc: src, Note: "目标编码无法表示部分字符，保留原文件"})
			} else {
				emit(FileResult{RelPath: rel, Category: CatFailed, SrcEnc: src, Note: "转换失败，保留原文件: " + cerr.Error()})
			}
			return
		}
		if string(out) == string(data) {
			emit(FileResult{RelPath: rel, Category: CatNoChange, SrcEnc: src})
			return
		}
		if err := fileutil.ReplaceFile(path, out); err != nil {
			emit(FileResult{RelPath: rel, Category: CatFailed, SrcEnc: src, Note: "写入失败，保留原文件: " + err.Error()})
			return
		}
		emit(FileResult{RelPath: rel, Category: CatConverted, SrcEnc: src})
	}
}
