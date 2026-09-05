package encodingx

import (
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

func TestDetect(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want Encoding
	}{
		{"empty", []byte{}, ASCII},
		{"ascii", []byte("hello world\r\n"), ASCII},
		{"utf8 plain", []byte("你好，世界"), UTF8},
		{"utf8 with bom", append([]byte{0xEF, 0xBB, 0xBF}, []byte("你好")...), UTF8BOM},
		{"gbk", gbkBytes("你好，世界"), GBK},
		{"gb2312 subset", []byte{0xC4, 0xE3, 0xBA, 0xC3}, GBK}, // 你好
		{"utf16 le bom", append([]byte{0xFF, 0xFE}, []byte{0x60, 0x4F, 0x7D, 0x59}...), UTF16LE},
		{"utf16 be bom", append([]byte{0xFE, 0xFF}, []byte{0x4F, 0x60, 0x59, 0x7D}...), UTF16BE},
		{"binary not utf8 not gbk", []byte{0xFF, 0x00, 0x81, 0x2F, 0x00, 0x01}, Unknown},
		{"invalid utf8 sequence", []byte{0xC4, 0xE3, 0x41}, GBK}, // 你A 按 GBK
	}
	for _, c := range cases {
		if got := Detect(c.data); got != c.want {
			t.Errorf("%s: Detect = %v, want %v", c.name, got, c.want)
		}
	}
}
