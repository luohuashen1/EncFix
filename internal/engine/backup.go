package engine

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// ResolveBackupDir 返回源工程同级的备份目录：
// <父目录>/<工程名>_backup_<YYYYMMDD_HHMMSS>；已存在同名（非空或为文件）则依次尝试
// _1、_2… 后缀，绝不覆盖既有目录。
func ResolveBackupDir(srcDir string, now time.Time) (string, error) {
	parent := filepath.Dir(filepath.Clean(srcDir))
	base := projectBaseName(srcDir)
	desired := filepath.Join(parent, fmt.Sprintf("%s_backup_%s", base, now.Format("20060102_150405")))
	return ResolveOutDir(desired)
}

// backupSource 将 srcDir 完整复制到其同级的备份目录，返回备份目录路径。
// 备份包含源工程内所有文件与目录（不受白名单/跳过规则影响）；任一读取或写入
// 失败即返回错误并清理不完整的备份目录，源工程不会被修改。
func backupSource(srcDir string, now time.Time) (string, error) {
	backupDir, err := ResolveBackupDir(srcDir, now)
	if err != nil {
		return "", err
	}
	if backupDir == srcDir || isInside(srcDir, backupDir) {
		return "", fmt.Errorf("备份目录不能位于源目录内: %s", backupDir)
	}
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return "", fmt.Errorf("创建备份目录失败: %w", err)
	}
	err = filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(srcDir, path)
		if rerr != nil {
			return rerr
		}
		dst := filepath.Join(backupDir, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("不支持的文件类型: %s", rel)
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return fmt.Errorf("读取 %s 失败: %w", rel, rerr)
		}
		if werr := os.WriteFile(dst, data, 0o644); werr != nil {
			return fmt.Errorf("写入备份 %s 失败: %w", rel, werr)
		}
		return nil
	})
	if err != nil {
		// 备份不完整时清理掉，避免留下误导性的半成品备份。
		_ = os.RemoveAll(backupDir)
		return "", err
	}
	return backupDir, nil
}
