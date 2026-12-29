package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"encfix/internal/clangfmt"
	"encfix/internal/encodingx"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func gbkBytes(s string) []byte {
	out, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(s))
	if err != nil {
		panic(err)
	}
	return out
}

// 构造混合编码夹具：a.c=GBK、b.py=UTF-8(中文)、c.txt=ASCII、d.png=假二进制、
// e.dat=白名单外文本(原样复制)、sub/.git 内文件(跳过)、bin 目录(跳过)。
func buildFixture(t *testing.T) string {
	t.Helper()
	src := t.TempDir()
	write := func(rel string, data []byte) {
		p := filepath.Join(src, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gbk := gbkBytes("int main() { printf(\"你好，世界\"); }")
	write("src/a.c", gbk)
	write("src/b.py", []byte("# coding 你好\nprint('hello')"))
	write("src/c.txt", []byte("plain ascii"))
	write("src/d.png", []byte{0x89, 0x50, 0x4E, 0x47, 0xFF, 0x00, 0x81})
	write("src/e.dat", []byte("some text with utf8 \xe4\xbd\xa0"))
	write("src/sub/keep.go", gbkBytes("package sub // 你好"))
	write("src/sub/.git/config", []byte("git internal"))
	write("src/bin/app.bin", []byte{0x00, 0x01, 0x02})
	return src
}

func runFixture(t *testing.T, src string, target encodingx.Encoding) (*Report, string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out")
	rep, err := Run(Options{SrcDir: src, DesiredOutDir: out, Target: target}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return rep, rep.OutDir
}

func TestRunConvertsToUTF8(t *testing.T) {
	src := buildFixture(t)
	rep, out := runFixture(t, src, encodingx.UTF8)

	// a.c 由 GBK 转 UTF-8
	data, err := os.ReadFile(filepath.Join(out, "src", "a.c"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("你好，世界")) {
		t.Fatalf("a.c 未转为 UTF-8: % x", data)
	}
	if bytes.Contains(data, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("输出不得含 UTF-8 BOM")
	}
	// b.py 保持 UTF-8 原样
	data, _ = os.ReadFile(filepath.Join(out, "src", "b.py"))
	if !bytes.Equal(data, []byte("# coding 你好\nprint('hello')")) {
		t.Fatalf("b.py 被意外改动: % x", data)
	}
	// c.txt ASCII 原样
	data, _ = os.ReadFile(filepath.Join(out, "src", "c.txt"))
	if string(data) != "plain ascii" {
		t.Fatal("c.txt 被意外改动")
	}
	// d.png 二进制原样复制
	data, _ = os.ReadFile(filepath.Join(out, "src", "d.png"))
	if !bytes.Equal(data, []byte{0x89, 0x50, 0x4E, 0x47, 0xFF, 0x00, 0x81}) {
		t.Fatal("d.png 未原样复制")
	}
	// e.dat 白名单外原样复制
	data, _ = os.ReadFile(filepath.Join(out, "src", "e.dat"))
	if string(data) != "some text with utf8 \xe4\xbd\xa0" {
		t.Fatal("e.dat 未原样复制")
	}
	// .git 与 bin 子树不存在
	if _, err := os.Stat(filepath.Join(out, "src", "sub", ".git")); !os.IsNotExist(err) {
		t.Fatal(".git 子树应被跳过")
	}
	if _, err := os.Stat(filepath.Join(out, "src", "bin")); !os.IsNotExist(err) {
		t.Fatal("bin 目录应被跳过")
	}
	// sub/keep.go 存在且被转换
	data, _ = os.ReadFile(filepath.Join(out, "src", "sub", "keep.go"))
	if !bytes.Contains(data, []byte("你好")) {
		t.Fatalf("keep.go 未转换: % x", data)
	}

	converted, noChange, copied, failed, skipped := rep.Counts()
	if converted != 2 { // a.c、keep.go
		t.Fatalf("converted = %d want 2", converted)
	}
	if noChange != 2 { // b.py、c.txt
		t.Fatalf("noChange = %d want 2", noChange)
	}
	if copied != 2 { // d.png、e.dat
		t.Fatalf("copied = %d want 2", copied)
	}
	if failed != 0 {
		t.Fatalf("failed = %d want 0", failed)
	}
	if skipped != 2 { // sub/.git、bin
		t.Fatalf("skipped = %d want 2", skipped)
	}
}

func TestRunTargetGBKUnrepresentableCopies(t *testing.T) {
	src := t.TempDir()
	// UTF-8 中文 + emoji 两个文件，目标 GBK
	if err := os.WriteFile(filepath.Join(src, "ok.py"), []byte("print('中文')"), 0o644); err != nil {
		t.Fatal(err)
	}
	emoji := []byte("emoji \xF0\x9F\x98\x80 here")
	if err := os.WriteFile(filepath.Join(src, "bad.py"), emoji, 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out")
	rep, err := Run(Options{SrcDir: src, DesiredOutDir: out, Target: encodingx.GBK}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// ok.py 转成 GBK
	data, _ := os.ReadFile(filepath.Join(out, "ok.py"))
	if !bytes.Equal(data, gbkBytes("print('中文')")) {
		t.Fatalf("ok.py 未转 GBK: % x", data)
	}
	// bad.py 转换失败：保留原 UTF-8 字节
	data, _ = os.ReadFile(filepath.Join(out, "bad.py"))
	if !bytes.Equal(data, emoji) {
		t.Fatalf("bad.py 应原样保留: % x", data)
	}
	// 按文件名断言分类，不依赖遍历顺序
	cat := map[string]Category{}
	for _, r := range rep.Results {
		cat[r.RelPath] = r.Category
	}
	if cat["ok.py"] != CatConverted {
		t.Fatalf("ok.py category = %v want %v", cat["ok.py"], CatConverted)
	}
	if cat["bad.py"] != CatFailed {
		t.Fatalf("bad.py category = %v want %v", cat["bad.py"], CatFailed)
	}
}

func TestRunRefusesOutInsideSrc(t *testing.T) {
	src := buildFixture(t)
	inner := filepath.Join(src, "converted")
	_, err := Run(Options{SrcDir: src, DesiredOutDir: inner}, nil)
	if err == nil {
		t.Fatal("want error when out dir is inside src")
	}
	if !strings.Contains(err.Error(), "源目录") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunSourceUnmodified(t *testing.T) {
	src := buildFixture(t)
	before := map[string][]byte{}
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, _ := os.ReadFile(p)
		rel, _ := filepath.Rel(src, p)
		before[rel] = data
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	runFixture(t, src, encodingx.UTF8)
	after := map[string][]byte{}
	err = filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, _ := os.ReadFile(p)
		rel, _ := filepath.Rel(src, p)
		after[rel] = data
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(before) != len(after) {
		t.Fatalf("source file count changed: %d -> %d", len(before), len(after))
	}
	for rel, data := range before {
		if !bytes.Equal(data, after[rel]) {
			t.Fatalf("source file %s modified", rel)
		}
	}
}

func TestWriteReport(t *testing.T) {
	src := buildFixture(t)
	rep, _ := runFixture(t, src, encodingx.UTF8)
	var buf bytes.Buffer
	if err := WriteReport(&buf, rep); err != nil {
		t.Fatal(err)
	}
	s := buf.String()
	// Markdown 结构断言：一级标题、统计表格表头、文件清单表头
	for _, want := range []string{
		"# EncFix 转换报告",
		"| 项目 | 数量 |",
		"| 已转换 | 2 |",
		"| 原样复制 | 2 |",
		"| 跳过 | 2 |",
		"## 文件清单",
		"| 分类 | 文件 | 说明 |",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("report missing %q:\n%s", want, s)
		}
	}
	// 逐文件行仍在
	for _, want := range []string{"a.c", ".git", "GBK/GB2312", "→"} {
		if !strings.Contains(s, want) {
			t.Fatalf("report missing %q:\n%s", want, s)
		}
	}
}

// TestRunFailsWhenOutRootCannotBeCreated 验证：输出根目录无法前置创建时 Run 必须返回
// 错误，而不是 (rep, nil) 静默成功。做法：让候选输出路径的父级是一个普通文件，使
// os.MkdirAll 必然失败（Windows 上 os.Stat 对 file\out 报 ENOENT，ResolveOutDir 视其
// 为不存在并原样返回该路径，随后前置 MkdirAll 报错触发此分支）。
func TestRunFailsWhenOutRootCannotBeCreated(t *testing.T) {
	src := t.TempDir()
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("not a dir"), 0o644); err != nil {
		t.Fatal(err)
	}
	desired := filepath.Join(blocker, "out")
	_, err := Run(Options{SrcDir: src, DesiredOutDir: desired}, nil)
	if err == nil {
		t.Fatal("want error when output root cannot be created")
	}
	if !strings.Contains(err.Error(), "创建输出目录失败") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestResolveReportPath(t *testing.T) {
	reportDir := t.TempDir()
	// 源工程目录名取末级：D:\work\my_project -> my_project
	srcDir := filepath.Join(filepath.FromSlash("D:/work"), "my_project")
	now := time.Date(2026, 9, 5, 15, 30, 12, 0, time.Local)

	// 目标目录下无同名文件：直接生成 工程名_时间.md
	got, err := ResolveReportPath(srcDir, reportDir, now)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(reportDir, "my_project_20260905_153012.md")
	if got != want {
		t.Fatalf("ResolveReportPath = %q, want %q", got, want)
	}

	// 已存在同名文件：追加 _1（不覆盖）
	if err := os.WriteFile(want, []byte("旧报告"), 0o644); err != nil {
		t.Fatal(err)
	}
	got2, err := ResolveReportPath(srcDir, reportDir, now)
	if err != nil {
		t.Fatal(err)
	}
	want2 := filepath.Join(reportDir, "my_project_20260905_153012_1.md")
	if got2 != want2 {
		t.Fatalf("ResolveReportPath(同名) = %q, want %q", got2, want2)
	}
	// 旧报告未被覆盖
	data, _ := os.ReadFile(want)
	if string(data) != "旧报告" {
		t.Fatalf("同名文件被覆盖: %q", data)
	}

	// _1 也占用：继续 _2
	if err := os.WriteFile(want2, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	got3, err := ResolveReportPath(srcDir, reportDir, now)
	if err != nil {
		t.Fatal(err)
	}
	if want3 := filepath.Join(reportDir, "my_project_20260905_153012_2.md"); got3 != want3 {
		t.Fatalf("ResolveReportPath = %q, want %q", got3, want3)
	}
}

func TestResolveReportPathEmptyDir(t *testing.T) {
	if _, err := ResolveReportPath("C:\\proj", "", time.Now()); err == nil {
		t.Fatal("want error for empty report dir")
	}
}

func TestDefaultOutDir(t *testing.T) {
	parent := t.TempDir()
	src := filepath.Join(parent, "my_project")

	// UTF-8 目标 → 同级 <工程名>_utf8
	got := DefaultOutDir(src, encodingx.UTF8)
	want := filepath.Join(parent, "my_project_utf8")
	if got != want {
		t.Fatalf("DefaultOutDir(utf8) = %q, want %q", got, want)
	}

	// GBK 目标 → 同级 <工程名>_gbk
	got = DefaultOutDir(src, encodingx.GBK)
	want = filepath.Join(parent, "my_project_gbk")
	if got != want {
		t.Fatalf("DefaultOutDir(gbk) = %q, want %q", got, want)
	}
}

// TestRunWithEmptyDesiredOut 验证：DesiredOutDir 为空时 Run 自动落到源工程同级的
// <工程名>_<目标编码> 目录（并按冲突策略递增，不覆盖、不动源）。
func TestRunWithEmptyDesiredOut(t *testing.T) {
	src := buildFixture(t)
	srcName := filepath.Base(src)
	parent := filepath.Dir(src)
	expected := filepath.Join(parent, srcName+"_utf8")

	rep, err := Run(Options{SrcDir: src, DesiredOutDir: "", Target: encodingx.UTF8}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.OutDir != expected {
		t.Fatalf("empty DesiredOutDir: OutDir = %q, want %q", rep.OutDir, expected)
	}
	if _, err := os.Stat(filepath.Join(expected, "src", "a.c")); err != nil {
		t.Fatalf("默认输出目录中未生成 a.c: %v", err)
	}
}

// TestRunWithEmptyDesiredOutCollision 验证：默认目录已存在且非空时自动用 _1，不覆盖。
func TestRunWithEmptyDesiredOutCollision(t *testing.T) {
	src := buildFixture(t)
	srcName := filepath.Base(src)
	parent := filepath.Dir(src)
	expected := filepath.Join(parent, srcName+"_utf8")
	// 先占用默认目录并放一个文件
	if err := os.MkdirAll(expected, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(expected, "occupied.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 再跑一次，输出应落到 _1
	rep, err := Run(Options{SrcDir: src, DesiredOutDir: "", Target: encodingx.UTF8}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want1 := expected + "_1"
	if rep.OutDir != want1 {
		t.Fatalf("collision: OutDir = %q, want %q", rep.OutDir, want1)
	}
	// 既有文件未被覆盖
	data, _ := os.ReadFile(filepath.Join(expected, "occupied.txt"))
	if string(data) != "x" {
		t.Fatal("既有文件被覆盖")
	}
}

// writeTree 在 dir 下按相对路径写入若干文件。
func writeTree(t *testing.T, dir string, files map[string][]byte) {
	t.Helper()
	for rel, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestResolveBackupDir(t *testing.T) {
	base := t.TempDir()
	parent := filepath.Join(base, "parent")
	src := filepath.Join(parent, "my_project")
	now := time.Date(2026, 9, 5, 15, 30, 12, 0, time.Local)

	got, err := ResolveBackupDir(src, now)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(parent, "my_project_backup_20260905_153012")
	if got != want {
		t.Fatalf("ResolveBackupDir = %q, want %q", got, want)
	}
	// 同名非空目录已存在 → _1
	if err := os.MkdirAll(want, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(want, "occupied.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	got2, err := ResolveBackupDir(src, now)
	if err != nil {
		t.Fatal(err)
	}
	if want2 := want + "_1"; got2 != want2 {
		t.Fatalf("ResolveBackupDir(collision) = %q, want %q", got2, want2)
	}
}

// TestRunInPlace 验证原地转换：需要转换的文本文件被就地改写；无需转换、
// 白名单外、跳过目录内的文件字节完全不变；同时在源目录同级生成完整备份。
func TestRunInPlace(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "my_project")
	origGBK := gbkBytes("int main() { printf(\"你好，世界\"); }")
	writeTree(t, src, map[string][]byte{
		"a.c":             origGBK,
		"b.py":            []byte("# coding 你好\nprint('hello')"),
		"c.txt":           []byte("plain ascii"),
		"d.png":           {0x89, 0x50, 0x4E, 0x47, 0xFF, 0x00, 0x81},
		"e.dat":           []byte("some text with utf8 \xe4\xbd\xa0"),
		"sub/keep.go":     gbkBytes("package sub // 你好"),
		"sub/.git/config": []byte("git internal"),
		"bin/app.bin":     {0x00, 0x01, 0x02},
	})

	rep, err := Run(Options{SrcDir: src, InPlace: true, Target: encodingx.UTF8}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// 需要转换的文件已原地转为 UTF-8
	data, _ := os.ReadFile(filepath.Join(src, "a.c"))
	if !bytes.Contains(data, []byte("你好，世界")) {
		t.Fatalf("a.c 未原地转为 UTF-8: % x", data)
	}
	if bytes.Contains(data, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("输出不得含 UTF-8 BOM")
	}
	data, _ = os.ReadFile(filepath.Join(src, "sub", "keep.go"))
	if !bytes.Contains(data, []byte("你好")) {
		t.Fatalf("keep.go 未原地转换: % x", data)
	}
	// 无需转换/白名单外/跳过目录：字节完全不变
	unchanged := map[string][]byte{
		"b.py":            []byte("# coding 你好\nprint('hello')"),
		"c.txt":           []byte("plain ascii"),
		"d.png":           {0x89, 0x50, 0x4E, 0x47, 0xFF, 0x00, 0x81},
		"e.dat":           []byte("some text with utf8 \xe4\xbd\xa0"),
		"sub/.git/config": []byte("git internal"),
		"bin/app.bin":     {0x00, 0x01, 0x02},
	}
	for rel, want := range unchanged {
		got, rerr := os.ReadFile(filepath.Join(src, filepath.FromSlash(rel)))
		if rerr != nil {
			t.Fatalf("%s: %v", rel, rerr)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("%s 被意外改动: % x", rel, got)
		}
	}
	// 备份位于源目录同级，保存的是转换前的原字节，且完整包含跳过目录内容
	if !rep.InPlace {
		t.Fatal("Report.InPlace 应为 true")
	}
	if rep.BackupDir == "" {
		t.Fatal("Report.BackupDir 为空")
	}
	if filepath.Dir(filepath.Clean(rep.BackupDir)) != filepath.Clean(root) {
		t.Fatalf("备份目录应在源目录同级: %q", rep.BackupDir)
	}
	if !strings.HasPrefix(filepath.Base(rep.BackupDir), "my_project_backup_") {
		t.Fatalf("备份目录名不符合 <工程名>_backup_<时间>: %q", rep.BackupDir)
	}
	backupA, _ := os.ReadFile(filepath.Join(rep.BackupDir, "a.c"))
	if !bytes.Equal(backupA, origGBK) {
		t.Fatalf("备份中的 a.c 应为转换前的原 GBK 字节: % x", backupA)
	}
	backupGit, _ := os.ReadFile(filepath.Join(rep.BackupDir, "sub", ".git", "config"))
	if string(backupGit) != "git internal" {
		t.Fatal("备份应完整包含跳过目录中的文件")
	}
	// 分类：a.c、keep.go 已转换；b.py、c.txt 无需转换；跳过 .git、bin 目录
	converted, noChange, copied, failed, skipped := rep.Counts()
	if converted != 2 || noChange != 2 || copied != 0 || failed != 0 || skipped != 2 {
		t.Fatalf("counts = %d/%d/%d/%d/%d, want 2/2/0/0/2", converted, noChange, copied, failed, skipped)
	}
	// 白名单外文件不进报告
	for _, r := range rep.Results {
		if r.RelPath == "d.png" || r.RelPath == "e.dat" {
			t.Fatalf("原地模式不应报告白名单外文件: %s", r.RelPath)
		}
	}
}

// TestRunInPlaceUnrepresentableKeepsOriginal 验证：目标编码无法表示某些字符时，
// 原文件保持原样，并记为转换失败。
func TestRunInPlaceUnrepresentableKeepsOriginal(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "proj")
	emoji := []byte("emoji \xF0\x9F\x98\x80 here")
	writeTree(t, src, map[string][]byte{"bad.py": emoji})

	rep, err := Run(Options{SrcDir: src, InPlace: true, Target: encodingx.GBK}, nil)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(src, "bad.py"))
	if !bytes.Equal(data, emoji) {
		t.Fatalf("转换失败时原文件应保持不变: % x", data)
	}
	if len(rep.Results) != 1 || rep.Results[0].Category != CatFailed {
		t.Fatalf("results = %+v", rep.Results)
	}
	if rep.BackupDir == "" {
		t.Fatal("备份目录为空")
	}
}

func TestWriteReportInPlace(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "proj")
	writeTree(t, src, map[string][]byte{"a.c": gbkBytes("// 你好")})
	rep, err := Run(Options{SrcDir: src, InPlace: true, Target: encodingx.UTF8}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := WriteReport(&buf, rep); err != nil {
		t.Fatal(err)
	}
	s := buf.String()
	for _, want := range []string{"原地转换", "备份目录", rep.BackupDir} {
		if !strings.Contains(s, want) {
			t.Fatalf("report missing %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "实际输出目录") {
		t.Fatalf("原地报告不应含 实际输出目录:\n%s", s)
	}
}

func TestRunConvertWithFormat(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "proj")
	out := filepath.Join(root, "out")
	writeTree(t, src, map[string][]byte{
		"a.c":  gbkBytes("int main(){if(1){return 0;}} // 你好\n"),
		"b.py": []byte("print('hi')\n"),
	})
	origA, _ := os.ReadFile(filepath.Join(src, "a.c"))

	rep, err := Run(Options{SrcDir: src, DesiredOutDir: out, Target: encodingx.UTF8, Format: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Format == nil {
		t.Fatal("rep.Format 为空")
	}
	if rep.Format.StyleSource != clangfmt.StyleSourceBuiltin {
		t.Fatalf("StyleSource = %q, want %q", rep.Format.StyleSource, clangfmt.StyleSourceBuiltin)
	}
	if rep.Format.Dir != rep.OutDir {
		t.Fatalf("Format.Dir = %q, want %q", rep.Format.Dir, rep.OutDir)
	}
	gotOut, _ := os.ReadFile(filepath.Join(out, "a.c"))
	wantOut := "int main()\n{\n    if (1)\n    {\n        return 0;\n    }\n} // 你好\n"
	if string(gotOut) != wantOut {
		t.Fatalf("out/a.c = %q, want %q", gotOut, wantOut)
	}
	// 源文件保持原样
	gotSrc, _ := os.ReadFile(filepath.Join(src, "a.c"))
	if !bytes.Equal(gotSrc, origA) {
		t.Fatal("输出目录模式下格式化不应改动源文件")
	}
	// b.py 不参与格式化
	gotPy, _ := os.ReadFile(filepath.Join(out, "b.py"))
	if string(gotPy) != "print('hi')\n" {
		t.Fatalf("b.py 被意外改动: %q", gotPy)
	}
	// 格式化结果里仅 a.c
	if len(rep.Format.Results) != 1 || rep.Format.Results[0].RelPath != "a.c" || rep.Format.Results[0].Status != clangfmt.StatusFormatted {
		t.Fatalf("Format.Results = %+v", rep.Format.Results)
	}
}

func TestRunInPlaceWithFormat(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "proj")
	writeTree(t, src, map[string][]byte{"a.c": gbkBytes("int main(){if(1){return 0;}} // 你好\n")})
	origGBK, _ := os.ReadFile(filepath.Join(src, "a.c"))

	rep, err := Run(Options{SrcDir: src, InPlace: true, Target: encodingx.UTF8, Format: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(src, "a.c"))
	want := "int main()\n{\n    if (1)\n    {\n        return 0;\n    }\n} // 你好\n"
	if string(got) != want {
		t.Fatalf("src/a.c = %q, want %q", got, want)
	}
	if rep.BackupDir == "" {
		t.Fatal("原地+格式化应有备份目录")
	}
	bk, _ := os.ReadFile(filepath.Join(rep.BackupDir, "a.c"))
	if !bytes.Equal(bk, origGBK) {
		t.Fatalf("备份应为转换前的原始 GBK 字节: % x", bk)
	}
	if rep.Format == nil || len(rep.Format.Results) != 1 {
		t.Fatalf("rep.Format = %+v", rep.Format)
	}
}

func TestRunWithFormatProjectConfig(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "proj")
	out := filepath.Join(root, "out")
	writeTree(t, src, map[string][]byte{
		".clang-format": []byte("BasedOnStyle: LLVM\nIndentWidth: 8\n"),
		"a.c":           []byte("int main() {\nif (1) {\nreturn 0;\n}\n}\n"),
	})
	rep, err := Run(Options{SrcDir: src, DesiredOutDir: out, Target: encodingx.UTF8, Format: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Format.StyleSource != clangfmt.StyleSourceProject {
		t.Fatalf("StyleSource = %q, want %q", rep.Format.StyleSource, clangfmt.StyleSourceProject)
	}
	got, _ := os.ReadFile(filepath.Join(out, "a.c"))
	want := "int main() {\n        if (1) {\n                return 0;\n        }\n}\n"
	if string(got) != want {
		t.Fatalf("out/a.c = %q, want %q", got, want)
	}
}

func TestRunWithFormatUserConfig(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "proj")
	out := filepath.Join(root, "out")
	cfgDir := t.TempDir()
	cfg := filepath.Join(cfgDir, "my.clang-format")
	writeTree(t, cfgDir, map[string][]byte{"my.clang-format": []byte("BasedOnStyle: LLVM\nIndentWidth: 2\n")})
	writeTree(t, src, map[string][]byte{"a.c": []byte("int main() {\nif (1) {\nreturn 0;\n}\n}\n")})

	rep, err := Run(Options{
		SrcDir: src, DesiredOutDir: out, Target: encodingx.UTF8,
		Format: true, FormatConfigFile: cfg,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Format.StyleSource != clangfmt.StyleSourceUser {
		t.Fatalf("StyleSource = %q, want %q", rep.Format.StyleSource, clangfmt.StyleSourceUser)
	}
	if rep.Format.StyleFile != cfg {
		t.Fatalf("StyleFile = %q, want %q", rep.Format.StyleFile, cfg)
	}
	got, _ := os.ReadFile(filepath.Join(out, "a.c"))
	want := "int main() {\n  if (1) {\n    return 0;\n  }\n}\n"
	if string(got) != want {
		t.Fatalf("out/a.c = %q, want %q", got, want)
	}
}

func TestRunWithFormatConfigMissing(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "proj")
	out := filepath.Join(root, "out")
	writeTree(t, src, map[string][]byte{"a.c": []byte("int main(){return 0;}\n")})
	_, err := Run(Options{
		SrcDir: src, DesiredOutDir: out, Target: encodingx.UTF8,
		Format: true, FormatConfigFile: filepath.Join(root, "nope.clang-format"),
	}, nil)
	if err == nil {
		t.Fatal("want error for missing format config")
	}
	if !strings.Contains(err.Error(), "格式化失败") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunWithFormatSkippedWhenCancelled(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "proj")
	out := filepath.Join(root, "out")
	writeTree(t, src, map[string][]byte{"a.c": []byte("int main(){return 0;}\n")})
	cancel := make(chan struct{})
	close(cancel)

	rep, err := Run(Options{SrcDir: src, DesiredOutDir: out, Target: encodingx.UTF8, Cancel: cancel, Format: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Cancelled {
		t.Fatal("Cancelled 应为 true")
	}
	if rep.Format != nil {
		t.Fatalf("取消时不应执行格式化: %+v", rep.Format)
	}
}

func TestRunFormatOnly(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "proj")
	orig := []byte("int main(){return 0;}\n")
	writeTree(t, src, map[string][]byte{"a.c": orig})

	rep, err := RunFormat(FormatOptions{SrcDir: src}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.FormatOnly {
		t.Fatal("FormatOnly 应为 true")
	}
	if !rep.InPlace {
		t.Fatal("InPlace 应为 true")
	}
	if rep.BackupDir == "" {
		t.Fatal("备份目录为空")
	}
	if rep.Format == nil || len(rep.Format.Results) != 1 || rep.Format.Results[0].Status != clangfmt.StatusFormatted {
		t.Fatalf("rep.Format = %+v", rep.Format)
	}
	got, _ := os.ReadFile(filepath.Join(src, "a.c"))
	want := "int main()\n{\n    return 0;\n}\n"
	if string(got) != want {
		t.Fatalf("src/a.c = %q, want %q", got, want)
	}
	bk, _ := os.ReadFile(filepath.Join(rep.BackupDir, "a.c"))
	if !bytes.Equal(bk, orig) {
		t.Fatalf("备份应为格式化前字节: %q", bk)
	}
}

func TestWriteReportWithFormat(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "proj")
	out := filepath.Join(root, "out")
	writeTree(t, src, map[string][]byte{"a.c": []byte("int main(){return 0;}\n")})
	rep, err := Run(Options{SrcDir: src, DesiredOutDir: out, Target: encodingx.UTF8, Format: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := WriteReport(&buf, rep); err != nil {
		t.Fatal(err)
	}
	s := buf.String()
	if !strings.Contains(s, "\n\n## 格式化\n") {
		t.Fatalf("格式化章节前应保留空行:\n%s", s)
	}
	for _, want := range []string{"## 格式化", "风格来源", "内置默认", "已格式化", "无需格式化", "格式化失败", "a.c"} {
		if !strings.Contains(s, want) {
			t.Fatalf("report missing %q:\n%s", want, s)
		}
	}
}

func TestWriteReportFormatOnly(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "proj")
	writeTree(t, src, map[string][]byte{"a.c": []byte("int main(){return 0;}\n")})
	rep, err := RunFormat(FormatOptions{SrcDir: src}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := WriteReport(&buf, rep); err != nil {
		t.Fatal(err)
	}
	s := buf.String()
	for _, want := range []string{"格式化报告", "仅格式化", "备份目录", rep.BackupDir, "## 格式化"} {
		if !strings.Contains(s, want) {
			t.Fatalf("report missing %q:\n%s", want, s)
		}
	}
	for _, notWant := range []string{"目标编码", "实际输出目录"} {
		if strings.Contains(s, notWant) {
			t.Fatalf("仅格式化报告不应含 %q:\n%s", notWant, s)
		}
	}
}

// 输出模式：转换阶段应先上报总量，再逐条递增直至 Done==Total==结果数。
func TestRunReportsConvertProgress(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "proj")
	writeTree(t, src, map[string][]byte{
		"a.c":        []byte("int x;\n"),
		"b.txt":      []byte("hello\n"),
		"sub/c.h":    []byte("int y;\n"),
		"bin/skip.c": []byte("skipped\n"),
	})
	var events []Progress
	rep, err := Run(Options{
		SrcDir: src, DesiredOutDir: filepath.Join(root, "out"), Target: encodingx.UTF8,
		Progress: func(p Progress) { events = append(events, p) },
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) == 0 {
		t.Fatal("未收到任何进度事件")
	}
	if events[0].Stage != StageConvert || events[0].Done != 0 || events[0].Total != 4 {
		t.Fatalf("首个进度事件 = %+v, want 转换 0/4", events[0])
	}
	last := events[len(events)-1]
	if last.Stage != StageConvert || last.Total != len(rep.Results) || last.Done != last.Total || last.Total != 4 {
		t.Fatalf("末个进度事件 = %+v, results=%d", last, len(rep.Results))
	}
	prev := 0
	for _, ev := range events {
		if ev.Stage != StageConvert || ev.Total != 4 {
			t.Fatalf("意外进度事件 %+v", ev)
		}
		if ev.Done < prev || ev.Done > ev.Total {
			t.Fatalf("进度非递增或越界: prev=%d ev=%+v", prev, ev)
		}
		prev = ev.Done
	}
}

// 原地模式：先备份（不确定进度），再转换；原地只统计白名单扩展名文件与跳过目录。
func TestRunInPlaceReportsBackupAndConvertProgress(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "proj")
	writeTree(t, src, map[string][]byte{
		"a.c":     []byte("int main(){return 0;}\n"),
		"b.txt":   []byte("hello\n"),
		"c.bin":   []byte{0, 1, 2},
		"sub/d.h": []byte("int y;\n"),
		"bin/e.c": []byte("int z;\n"),
	})
	var events []Progress
	rep, err := Run(Options{
		SrcDir: src, Target: encodingx.UTF8, InPlace: true,
		Progress: func(p Progress) { events = append(events, p) },
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if events[0].Stage != StageBackup || events[0].Total != 0 {
		t.Fatalf("首个事件应为不确定备份进度，got %+v", events[0])
	}
	var conv []Progress
	for _, ev := range events {
		if ev.Stage == StageConvert {
			conv = append(conv, ev)
		}
	}
	if len(conv) == 0 {
		t.Fatal("未收到转换进度事件")
	}
	last := conv[len(conv)-1]
	if last.Total != 4 || last.Done != last.Total || last.Total != len(rep.Results) {
		t.Fatalf("末个转换事件 = %+v, results=%d", last, len(rep.Results))
	}
}

// 转换+格式化：格式化阶段单独上报 0..Total，Total 等于格式化结果数。
func TestRunWithFormatReportsFormatProgress(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "proj")
	writeTree(t, src, map[string][]byte{
		"a.c":   []byte("int main(){return 0;}\n"),
		"b.txt": []byte("hello\n"),
	})
	var events []Progress
	rep, err := Run(Options{
		SrcDir: src, DesiredOutDir: filepath.Join(root, "out"), Target: encodingx.UTF8,
		Format:   true,
		Progress: func(p Progress) { events = append(events, p) },
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Format == nil {
		t.Fatal("rep.Format 为空")
	}
	var fmtEvents []Progress
	for _, ev := range events {
		if ev.Stage == StageFormat {
			fmtEvents = append(fmtEvents, ev)
		}
	}
	if len(fmtEvents) == 0 {
		t.Fatal("未收到格式化进度事件")
	}
	if fmtEvents[0].Done != 0 || fmtEvents[0].Total != 1 {
		t.Fatalf("首个格式化事件 = %+v, want 0/1", fmtEvents[0])
	}
	last := fmtEvents[len(fmtEvents)-1]
	if last.Total != 1 || last.Done != last.Total || last.Total != len(rep.Format.Results) {
		t.Fatalf("末个格式化事件 = %+v, results=%d", last, len(rep.Format.Results))
	}
}

// 仅格式化：备份先上报不确定进度，随后格式化阶段上报 0..Total。
func TestRunFormatReportsProgress(t *testing.T) {
	src := filepath.Join(t.TempDir(), "proj")
	writeTree(t, src, map[string][]byte{
		"a.c":   []byte("int main(){return 0;}\n"),
		"b.c":   []byte("int f(){return 1;}\n"),
		"c.txt": []byte("not formatted\n"),
	})
	var events []Progress
	rep, err := RunFormat(FormatOptions{
		SrcDir:   src,
		Progress: func(p Progress) { events = append(events, p) },
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Format == nil {
		t.Fatal("rep.Format 为空")
	}
	if events[0].Stage != StageBackup || events[0].Total != 0 {
		t.Fatalf("首个事件应为不确定备份进度，got %+v", events[0])
	}
	var fmtEvents []Progress
	for _, ev := range events {
		if ev.Stage == StageFormat {
			fmtEvents = append(fmtEvents, ev)
		}
	}
	if len(fmtEvents) == 0 {
		t.Fatal("未收到格式化进度事件")
	}
	if fmtEvents[0].Done != 0 || fmtEvents[0].Total != 2 {
		t.Fatalf("首个格式化事件 = %+v, want 0/2", fmtEvents[0])
	}
	last := fmtEvents[len(fmtEvents)-1]
	if last.Total != 2 || last.Done != last.Total || last.Total != len(rep.Format.Results) {
		t.Fatalf("末个格式化事件 = %+v, results=%d", last, len(rep.Format.Results))
	}
}
