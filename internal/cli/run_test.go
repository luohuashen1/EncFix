package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func gbkBytes(s string) []byte {
	out, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(s))
	if err != nil {
		panic(err)
	}
	return out
}

func TestRunConvert(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "a.c"), gbkBytes("// 你好"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out")
	report := filepath.Join(t.TempDir(), "report.txt")

	var stdout, stderr bytes.Buffer
	code := Run([]string{"convert", "-src", src, "-out", out, "-target", "utf-8", "-report", report}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "实际输出目录") {
		t.Fatalf("stdout 缺少实际输出目录:\n%s", stdout.String())
	}
	// 报告文件存在且为 UTF-8
	data, err := os.ReadFile(report)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("转换报告")) {
		t.Fatal("report 内容异常")
	}
	if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("report 不应带 BOM")
	}
	// 输出文件已转 UTF-8
	outData, _ := os.ReadFile(filepath.Join(out, "a.c"))
	if !bytes.Contains(outData, []byte("你好")) {
		t.Fatalf("输出未转 UTF-8: % x", outData)
	}
}

func TestRunTargetGB2312EquivGBK(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "a.c"), []byte("// 中文"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"convert", "-src", src, "-out", out, "-target", "gb2312"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr.String())
	}
	data, _ := os.ReadFile(filepath.Join(out, "a.c"))
	if !bytes.Equal(data, gbkBytes("// 中文")) {
		t.Fatalf("gb2312 目标应按 GBK 输出: % x", data)
	}
}

func TestRunUsageErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	src := t.TempDir()
	// 缺 -out
	if code := Run([]string{"convert", "-src", src}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing -out want 2, got %d", code)
	}
	// 非法目标
	stderr.Reset()
	if code := Run([]string{"convert", "-src", src, "-out", filepath.Join(t.TempDir(), "o"), "-target", "big5"}, &stdout, &stderr); code != 2 {
		t.Fatalf("bad target want 2, got %d", code)
	}
	// 未知子命令
	stderr.Reset()
	if code := Run([]string{"frobnicate"}, &stdout, &stderr); code != 2 {
		t.Fatalf("unknown subcommand want 2, got %d", code)
	}
}

func TestRunSrcMissing(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"convert", "-src", filepath.Join(t.TempDir(), "nope"), "-out", filepath.Join(t.TempDir(), "o")}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("missing src dir want 1, got %d", code)
	}
}
