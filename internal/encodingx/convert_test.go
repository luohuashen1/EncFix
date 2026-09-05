package encodingx

import (
	"bytes"
	"errors"
	"testing"
)

func TestConvertUTF8Target(t *testing.T) {
	// GBK -> UTF-8 无 BOM
	gbk := gbkBytes("你好，世界 ABC 123")
	out, err := Convert(gbk, GBK, UTF8)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(out), "你好，世界 ABC 123"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if bytes.Contains(out, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("output must not contain UTF-8 BOM")
	}
}

func TestConvertStripUTF8BOM(t *testing.T) {
	in := append([]byte{0xEF, 0xBB, 0xBF}, []byte("你好")...)
	out, err := Convert(in, UTF8BOM, UTF8)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(out), "你好"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestConvertUTF16ToUTF8(t *testing.T) {
	le := append([]byte{0xFF, 0xFE}, []byte{0x60, 0x4F, 0x7D, 0x59}...) // 你好
	out, err := Convert(le, UTF16LE, UTF8)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(out), "你好"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestConvertGBKTargetRoundTrip(t *testing.T) {
	utf8in := []byte("你好，世界 ABC 123")
	out, err := Convert(utf8in, UTF8, GBK)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, gbkBytes("你好，世界 ABC 123")) {
		t.Fatalf("gbk output mismatch: % x", out)
	}
}

func TestConvertGBKUnrepresentable(t *testing.T) {
	// emoji 无法用 GBK 表示
	_, err := Convert([]byte("hello \xF0\x9F\x98\x80 world"), UTF8, GBK)
	if !errors.Is(err, ErrUnrepresentable) {
		t.Fatalf("want ErrUnrepresentable, got %v", err)
	}
}

func TestConvertUTF16OddLength(t *testing.T) {
	_, err := Convert([]byte{0xFF, 0xFE, 0x60}, UTF16LE, UTF8)
	if err == nil {
		t.Fatal("want error for odd-length UTF-16")
	}
}
