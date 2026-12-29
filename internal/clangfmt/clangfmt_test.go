package clangfmt

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFormatDirBuiltinStyle(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.c"), []byte("int main(){if(1){return 0;}}\n"))
	writeFile(t, filepath.Join(dir, "b.txt"), []byte("int main(){return 0;}\n"))

	res, err := Format(Options{Dir: dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.StyleSource != StyleSourceBuiltin {
		t.Fatalf("StyleSource = %q, want %q", res.StyleSource, StyleSourceBuiltin)
	}
	if res.StyleFile != "" {
		t.Fatalf("内置默认 StyleFile 应为空，got %q", res.StyleFile)
	}
	if len(res.Results) != 1 {
		t.Fatalf("results = %+v, want 仅 a.c 一条", res.Results)
	}
	if res.Results[0].RelPath != "a.c" || res.Results[0].Status != StatusFormatted {
		t.Fatalf("result = %+v", res.Results[0])
	}
	got, _ := os.ReadFile(filepath.Join(dir, "a.c"))
	want := "int main()\n{\n    if (1)\n    {\n        return 0;\n    }\n}\n"
	if string(got) != want {
		t.Fatalf("formatted a.c = %q, want %q", got, want)
	}
	// 非格式化扩展名文件不动、不进结果
	gotTxt, _ := os.ReadFile(filepath.Join(dir, "b.txt"))
	if string(gotTxt) != "int main(){return 0;}\n" {
		t.Fatalf("b.txt 被意外改动: %q", gotTxt)
	}
}

func TestFormatDirProjectConfig(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".clang-format"), []byte("BasedOnStyle: LLVM\nIndentWidth: 8\n"))
	writeFile(t, filepath.Join(dir, "a.c"), []byte("int main() {\nif (1) {\nreturn 0;\n}\n}\n"))

	res, err := Format(Options{Dir: dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.StyleSource != StyleSourceProject {
		t.Fatalf("StyleSource = %q, want %q", res.StyleSource, StyleSourceProject)
	}
	if res.StyleFile != filepath.Join(dir, ".clang-format") {
		t.Fatalf("StyleFile = %q, want %q", res.StyleFile, filepath.Join(dir, ".clang-format"))
	}
	got, _ := os.ReadFile(filepath.Join(dir, "a.c"))
	want := "int main() {\n        if (1) {\n                return 0;\n        }\n}\n"
	if string(got) != want {
		t.Fatalf("formatted a.c = %q, want %q", got, want)
	}
}

func TestFormatDirUserConfigOverridesProject(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".clang-format"), []byte("BasedOnStyle: LLVM\nIndentWidth: 8\n"))
	user := filepath.Join(t.TempDir(), "我的风格.clang-format")
	writeFile(t, user, []byte("BasedOnStyle: LLVM\nIndentWidth: 2\n"))
	writeFile(t, filepath.Join(dir, "a.c"), []byte("int main() {\nif (1) {\nreturn 0;\n}\n}\n"))

	res, err := Format(Options{Dir: dir, ConfigFile: user}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.StyleSource != StyleSourceUser {
		t.Fatalf("StyleSource = %q, want %q", res.StyleSource, StyleSourceUser)
	}
	if res.StyleFile != user {
		t.Fatalf("StyleFile = %q, want %q", res.StyleFile, user)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "a.c"))
	want := "int main() {\n  if (1) {\n    return 0;\n  }\n}\n"
	if string(got) != want {
		t.Fatalf("formatted a.c = %q, want %q", got, want)
	}
}

func TestFormatDirUserConfigMissingIsError(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.c"), []byte("int main(){return 0;}\n"))
	_, err := Format(Options{Dir: dir, ConfigFile: filepath.Join(t.TempDir(), "不存在.clang-format")}, nil)
	if err == nil {
		t.Fatal("want error for missing user config")
	}
}

func TestFormatDirSkipDirAndExts(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.c"), []byte("int main(){return 0;}\n"))
	writeFile(t, filepath.Join(dir, "sub", "b.c"), []byte("int f(){return 1;}\n"))
	writeFile(t, filepath.Join(dir, "skip", "c.c"), []byte("int g(){return 2;}\n"))
	writeFile(t, filepath.Join(dir, "d.py"), []byte("x  =  1\n"))

	res, err := Format(Options{Dir: dir, SkipDirs: []string{"skip"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Results) != 2 {
		t.Fatalf("results = %+v, want 2 条（a.c、sub/b.c）", res.Results)
	}
	// skip 目录不动
	gotC, _ := os.ReadFile(filepath.Join(dir, "skip", "c.c"))
	if string(gotC) != "int g(){return 2;}\n" {
		t.Fatalf("skip/c.c 被意外改动: %q", gotC)
	}
	// 非格式化扩展名不动
	gotPy, _ := os.ReadFile(filepath.Join(dir, "d.py"))
	if string(gotPy) != "x  =  1\n" {
		t.Fatalf("d.py 被意外改动: %q", gotPy)
	}
}

func TestFormatDirCustomExts(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.c"), []byte("int main(){return 0;}\n"))
	writeFile(t, filepath.Join(dir, "b.h"), []byte("int f(){return 1;}\n"))

	res, err := Format(Options{Dir: dir, Exts: []string{".h"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Results) != 1 || res.Results[0].RelPath != "b.h" {
		t.Fatalf("results = %+v, want 仅 b.h", res.Results)
	}
	// a.c 不动
	gotA, _ := os.ReadFile(filepath.Join(dir, "a.c"))
	if string(gotA) != "int main(){return 0;}\n" {
		t.Fatalf("a.c 被意外改动: %q", gotA)
	}
}

func TestFormatDirUnchanged(t *testing.T) {
	dir := t.TempDir()
	formatted := "int main()\n{\n    return 0;\n}\n"
	writeFile(t, filepath.Join(dir, "a.c"), []byte(formatted))

	res, err := Format(Options{Dir: dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Results) != 1 || res.Results[0].Status != StatusUnchanged {
		t.Fatalf("results = %+v, want 无需格式化", res.Results)
	}
}

func TestFormatDirPreservesGBKBytes(t *testing.T) {
	dir := t.TempDir()
	gbk := []byte{0xC4, 0xE3, 0xBA, 0xC3} // 你好（GBK）
	orig := append([]byte("int  main( ){ return 0; } // "), gbk...)
	orig = append(orig, '\n')
	writeFile(t, filepath.Join(dir, "a.c"), orig)

	res, err := Format(Options{Dir: dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Results[0].Status != StatusFormatted {
		t.Fatalf("status = %q", res.Results[0].Status)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "a.c"))
	if !bytes.Contains(got, gbk) {
		t.Fatalf("GBK 注释字节未保留: % x", got)
	}
	if !bytes.Contains(got, []byte("int main()")) {
		t.Fatalf("代码未被格式化: % x", got)
	}
}

func TestFormatDirFailureRecordedAndOriginalKept(t *testing.T) {
	dir := t.TempDir()
	badCfg := filepath.Join(t.TempDir(), "bad.clang-format")
	writeFile(t, badCfg, []byte("BasedOnStyle: NotARealStyle\n"))
	orig := []byte("int main(){return 0;}\n")
	writeFile(t, filepath.Join(dir, "a.c"), orig)

	res, err := Format(Options{Dir: dir, ConfigFile: badCfg}, nil)
	if err != nil {
		t.Fatalf("非法风格内容应按文件级失败记录，不应返回错误: %v", err)
	}
	if len(res.Results) != 1 || res.Results[0].Status != StatusFailed {
		t.Fatalf("results = %+v", res.Results)
	}
	if res.Results[0].Note == "" {
		t.Fatal("失败结果应带 Note")
	}
	got, _ := os.ReadFile(filepath.Join(dir, "a.c"))
	if !bytes.Equal(got, orig) {
		t.Fatalf("失败时原文件应保持不变: %q", got)
	}
}

func TestFormatDirCancel(t *testing.T) {
	dir := t.TempDir()
	orig := []byte("int main(){return 0;}\n")
	writeFile(t, filepath.Join(dir, "a.c"), orig)
	cancel := make(chan struct{})
	close(cancel)

	res, err := Format(Options{Dir: dir, Cancel: cancel}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Cancelled {
		t.Fatal("Cancelled 应为 true")
	}
	if len(res.Results) != 0 {
		t.Fatalf("取消后不应产生结果: %+v", res.Results)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "a.c"))
	if !bytes.Equal(got, orig) {
		t.Fatalf("取消后文件不应被改动: %q", got)
	}
}

func TestFormatDirChinesePath(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "中文工程", "子目录")
	writeFile(t, filepath.Join(dir, "测试.c"), []byte("int main(){return 0;}\n"))

	res, err := Format(Options{Dir: dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Results) != 1 || res.Results[0].Status != StatusFormatted {
		t.Fatalf("results = %+v", res.Results)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "测试.c"))
	if !strings.Contains(string(got), "int main()") {
		t.Fatalf("中文路径文件未被格式化: %q", got)
	}
}

func TestFormatDirInvalidDir(t *testing.T) {
	if _, err := Format(Options{Dir: filepath.Join(t.TempDir(), "nope")}, nil); err == nil {
		t.Fatal("目录不存在应返回错误")
	}
}

func TestFormatDirInvalidExe(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.c"), []byte("int main(){return 0;}\n"))
	if _, err := Format(Options{Dir: dir, ExePath: filepath.Join(t.TempDir(), "nope.exe")}, nil); err == nil {
		t.Fatal("无效 clang-format 路径应返回错误")
	}
}

func TestCountFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.c"), []byte("int a;\n"))
	writeFile(t, filepath.Join(dir, "b.txt"), []byte("x\n"))
	writeFile(t, filepath.Join(dir, "sub", "c.cpp"), []byte("int c;\n"))
	writeFile(t, filepath.Join(dir, "bin", "d.c"), []byte("int d;\n"))

	if got := CountFiles(dir, nil, nil); got != 3 {
		t.Fatalf("默认扩展名且不跳过目录: CountFiles = %d, want 3", got)
	}
	if got := CountFiles(dir, []string{".txt"}, []string{"bin"}); got != 1 {
		t.Fatalf("自定义扩展名 .txt 且跳过 bin: CountFiles = %d, want 1", got)
	}
	if got := CountFiles(dir, nil, []string{"bin"}); got != 2 {
		t.Fatalf("默认扩展名且跳过 bin: CountFiles = %d, want 2", got)
	}
}
