package engine

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// ResolveOutDir 按冲突策略解析实际输出目录：
// 目标路径不存在或为空目录则直接使用；否则依次尝试 "_1"、"_2"…
func ResolveOutDir(desired string) (string, error) {
	if strings.TrimSpace(desired) == "" {
		return "", errors.New("输出目录不能为空")
	}
	for i := 0; ; i++ {
		cand := desired
		if i > 0 {
			cand = fmt.Sprintf("%s_%d", desired, i)
		}
		fi, err := os.Stat(cand)
		if os.IsNotExist(err) {
			return cand, nil
		}
		if err != nil {
			return "", err
		}
		if fi.IsDir() {
			entries, rerr := os.ReadDir(cand)
			if rerr != nil {
				return "", rerr
			}
			if len(entries) == 0 {
				return cand, nil
			}
		}
		// 是文件或非空目录：继续递增
	}
}
