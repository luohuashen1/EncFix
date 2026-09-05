package encodingx

import (
	"bytes"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

type Encoding int

const (
	Unknown Encoding = iota
	ASCII
	UTF8
	UTF8BOM
	UTF16LE
	UTF16BE
	GBK
)

func (e Encoding) String() string {
	switch e {
	case ASCII:
		return "ASCII"
	case UTF8:
		return "UTF-8"
	case UTF8BOM:
		return "UTF-8(BOM)"
	case UTF16LE:
		return "UTF-16 LE"
	case UTF16BE:
		return "UTF-16 BE"
	case GBK:
		return "GBK/GB2312"
	default:
		return "Unknown"
	}
}

func Detect(b []byte) Encoding {
	switch {
	case len(b) >= 3 && bytes.Equal(b[:3], []byte{0xEF, 0xBB, 0xBF}):
		return UTF8BOM
	case len(b) >= 2 && bytes.Equal(b[:2], []byte{0xFF, 0xFE}):
		return UTF16LE
	case len(b) >= 2 && bytes.Equal(b[:2], []byte{0xFE, 0xFF}):
		return UTF16BE
	case isASCII(b):
		return ASCII
	case utf8.Valid(b):
		return UTF8
	case gbkRoundTrip(b):
		return GBK
	default:
		return Unknown
	}
}

func isASCII(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
	}
	return true
}

// gbkRoundTrip 判定整段字节能否按 GBK 无损解码再无损还原。
func gbkRoundTrip(b []byte) bool {
	dec, err := simplifiedchinese.GBK.NewDecoder().Bytes(b)
	if err != nil {
		return false
	}
	enc, err := simplifiedchinese.GBK.NewEncoder().Bytes(dec)
	if err != nil {
		return false
	}
	return bytes.Equal(enc, b)
}
