package engine

import (
	"io/fs"
	"path/filepath"
	"strings"
)

// 处理阶段名（用于进度显示）。
const (
	StageBackup  = "备份原工程"
	StageConvert = "转换"
	StageFormat  = "格式化"
)

// Progress 描述整体处理进度：Done/Total 为当前阶段已完成与总量；
// Total<=0 表示该阶段进度不确定（如备份阶段），界面应显示为忙碌状态。
type Progress struct {
	Stage string
	Done  int
	Total int
}

// countConvertItems 预扫描源目录，统计转换阶段将产生的进度条目数：
// 跳过目录记 1 条；输出模式每个文件记 1 条；原地模式仅白名单扩展名文件记 1 条。
func countConvertItems(srcAbs string, whiteSet, skipSet map[string]bool, inPlace bool) int {
	total := 0
	_ = filepath.WalkDir(srcAbs, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				total++
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(srcAbs, path)
		if rerr != nil {
			return nil
		}
		if d.IsDir() {
			if rel == "." {
				return nil
			}
			if skipSet[strings.ToLower(d.Name())] {
				total++
				return filepath.SkipDir
			}
			return nil
		}
		if inPlace {
			if whiteSet[strings.ToLower(filepath.Ext(path))] {
				total++
			}
			return nil
		}
		total++
		return nil
	})
	return total
}
