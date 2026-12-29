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
	reportDir := filepath.Join(t.TempDir(), "reports")

	var stdout, stderr bytes.Buffer
	code := Run([]string{"convert", "-src", src, "-out", out, "-target", "utf-8", "-report", reportDir}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "实际输出目录") {
		t.Fatalf("stdout 缺少实际输出目录:\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "报告文件") {
		t.Fatalf("stdout 缺少报告文件路径:\n%s", stdout.String())
	}
	// 报告目录下自动生成 工程名_时间.md（仅一个 .md 文件）
	entries, err := os.ReadDir(reportDir)
	if err != nil {
		t.Fatal(err)
	}
	var mdFiles []string
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".md" {
			mdFiles = append(mdFiles, filepath.Join(reportDir, e.Name()))
		}
	}
	if len(mdFiles) != 1 {
		t.Fatalf("期望生成 1 个 .md 报告，实际 %d 个: %v", len(mdFiles), entries)
	}
	report := mdFiles[0]
	// 文件名含工程目录名（src 的 base）与时间戳
	if !strings.Contains(filepath.Base(report), filepath.Base(src)+"_20") {
		t.Fatalf("报告文件名缺少 工程名_时间: %s", filepath.Base(report))
	}
	// 内容为 Markdown 且无 BOM
	data, err := os.ReadFile(report)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("# EncFix 转换报告")) {
		t.Fatal("report 不是 Markdown")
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
	// 缺 -src（-out 可省略，不再报错）
	if code := Run([]string{"convert", "-out", filepath.Join(t.TempDir(), "o")}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing -src want 2, got %d", code)
	}
	// 非法目标
	stderr.Reset()
	src := t.TempDir()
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

func TestRunConvertNoOutDefaultsToSibling(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "a.c"), gbkBytes("// 你好"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 省略 -out：应输出到源工程同级的 <工程名>_utf8
	var stdout, stderr bytes.Buffer
	code := Run([]string{"convert", "-src", src, "-target", "utf-8"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr.String())
	}
	expected := filepath.Join(filepath.Dir(src), filepath.Base(src)+"_utf8")
	if !strings.Contains(stdout.String(), "实际输出目录: "+expected) {
		t.Fatalf("stdout 未打印默认同级输出目录 %q:\n%s", expected, stdout.String())
	}
	outData, err := os.ReadFile(filepath.Join(expected, "a.c"))
	if err != nil {
		t.Fatalf("默认输出目录中未生成 a.c: %v", err)
	}
	if !bytes.Contains(outData, []byte("你好")) {
		t.Fatalf("输出未转 UTF-8: % x", outData)
	}
}

func TestRunConvertInPlace(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "my_project")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a.c"), gbkBytes("// 你好"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{"convert", "-src", src, "-inplace", "-target", "utf-8"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr.String())
	}
	// 源文件已原地转为 UTF-8
	data, err := os.ReadFile(filepath.Join(src, "a.c"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("你好")) {
		t.Fatalf("未原地转换: % x", data)
	}
	if !strings.Contains(stdout.String(), "备份目录") {
		t.Fatalf("stdout 缺少备份目录:\n%s", stdout.String())
	}
	// 同级存在备份目录
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "my_project_backup_") {
			found = true
		}
	}
	if !found {
		t.Fatal("未生成备份目录")
	}
}

func TestRunConvertInPlaceOutConflict(t *testing.T) {
	src := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := Run([]string{"convert", "-src", src, "-inplace", "-out", filepath.Join(t.TempDir(), "o")}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("inplace + out want 2, got %d", code)
	}
}

func TestRunConvertWithFormat(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "proj")
	out := filepath.Join(root, "out")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a.c"), gbkBytes("int main(){return 0;}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{"convert", "-src", src, "-out", out, "-format"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr.String())
	}
	got, err := os.ReadFile(filepath.Join(out, "a.c"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "int main()\n{\n    return 0;\n}\n" {
		t.Fatalf("out/a.c = %q", got)
	}
	if !strings.Contains(stdout.String(), "格式化") {
		t.Fatalf("stdout 缺少格式化统计:\n%s", stdout.String())
	}
}

func TestRunFormatSubcommand(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "proj")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a.c"), []byte("int main(){return 0;}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reportDir := filepath.Join(root, "reports")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"format", "-src", src, "-report", reportDir}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr.String())
	}
	got, _ := os.ReadFile(filepath.Join(src, "a.c"))
	if string(got) != "int main()\n{\n    return 0;\n}\n" {
		t.Fatalf("src/a.c = %q", got)
	}
	if !strings.Contains(stdout.String(), "备份目录") || !strings.Contains(stdout.String(), "已格式化") {
		t.Fatalf("stdout 缺少备份目录/统计:\n%s", stdout.String())
	}
	// 备份目录存在于源工程同级
	entries, _ := os.ReadDir(root)
	found := false
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "proj_backup_") {
			found = true
		}
	}
	if !found {
		t.Fatal("未生成备份目录")
	}
	// 报告已写出且为格式化报告
	entries, _ = os.ReadDir(reportDir)
	found = false
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".md" {
			found = true
		}
	}
	if !found {
		t.Fatal("未生成报告文件")
	}
}

func TestRunFormatUsageErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"format"}, &stdout, &stderr); code != 2 {
		t.Fatalf("format without -src want 2, got %d", code)
	}
}

func TestRunFormatConfigMissing(t *testing.T) {
	src := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := Run([]string{"format", "-src", src, "-format-config", filepath.Join(t.TempDir(), "nope.clang-format")}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("missing format config want 1, got %d", code)
	}
}
