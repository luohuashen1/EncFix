package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"encfix/internal/clangfmt"
)

// FormatOptions 是独立「仅格式化」模式的参数。
type FormatOptions struct {
	SrcDir           string
	SkipDirNames     []string
	FormatConfigFile string
	FormatExePath    string
	FormatExts       []string
	Cancel           <-chan struct{}
	// Progress 可选：整体进度回调（备份阶段为不确定进度，格式化阶段为确定进度）。
	Progress func(Progress)
}

// RunFormat 对源工程先完整备份，再按 .clang-format 原地格式化。
func RunFormat(opts FormatOptions, progress func(clangfmt.FileResult)) (*Report, error) {
	fi, err := os.Stat(opts.SrcDir)
	if err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("源目录无效: %v", opts.SrcDir)
	}
	srcAbs, _ := filepath.Abs(opts.SrcDir)
	skips := opts.SkipDirNames
	if len(skips) == 0 {
		skips = DefaultSkipDirs
	}
	prog := opts.Progress
	if prog == nil {
		prog = func(Progress) {}
	}
	prog(Progress{Stage: StageBackup})
	backupDir, err := backupSource(srcAbs, time.Now())
	if err != nil {
		return nil, fmt.Errorf("备份原工程失败: %w", err)
	}
	total := clangfmt.CountFiles(srcAbs, opts.FormatExts, skips)
	done := 0
	prog(Progress{Stage: StageFormat, Done: 0, Total: total})
	wrapped := func(res clangfmt.FileResult) {
		if progress != nil {
			progress(res)
		}
		done++
		if done > total {
			total = done
		}
		prog(Progress{Stage: StageFormat, Done: done, Total: total})
	}
	fres, ferr := clangfmt.Format(clangfmt.Options{
		Dir:        srcAbs,
		StyleDir:   srcAbs,
		ConfigFile: opts.FormatConfigFile,
		ExePath:    opts.FormatExePath,
		Exts:       opts.FormatExts,
		SkipDirs:   skips,
		Cancel:     opts.Cancel,
	}, wrapped)
	if ferr != nil {
		return nil, fmt.Errorf("格式化失败: %w", ferr)
	}
	return &Report{
		SrcDir:     srcAbs,
		OutDir:     srcAbs,
		InPlace:    true,
		BackupDir:  backupDir,
		FormatOnly: true,
		Format:     fres,
		StartedAt:  time.Now(),
		Cancelled:  fres.Cancelled,
	}, nil
}
