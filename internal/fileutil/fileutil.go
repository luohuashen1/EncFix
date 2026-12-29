package fileutil

import "os"

// ReplaceFile 以同目录临时文件 + 原子改名的方式替换原文件，保留原文件权限位。
func ReplaceFile(path string, data []byte) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp := path + ".encfix.tmp"
	if err := os.WriteFile(tmp, data, fi.Mode().Perm()); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
