package encodingx

import (
	"errors"
	"fmt"
	"slices"
	"unicode/utf16"

	"golang.org/x/text/encoding/simplifiedchinese"
)

var ErrUnrepresentable = errors.New("字符无法用目标编码表示")

// Convert 将 data 从 src 编码解码为 Unicode，再编码为 dst。
// 目标为 UTF8 时输出无 BOM；目标为 GBK 时若字符不可表示返回 ErrUnrepresentable。
func Convert(data []byte, src Encoding, dst Encoding) ([]byte, error) {
	text, err := decodeText(data, src)
	if err != nil {
		return nil, err
	}
	return encodeText(text, dst)
}

func decodeText(data []byte, src Encoding) (string, error) {
	switch src {
	case ASCII, UTF8:
		return string(data), nil
	case UTF8BOM:
		if len(data) >= 3 {
			data = data[3:]
		}
		return string(data), nil
	case UTF16LE, UTF16BE:
		return decodeUTF16(data, src)
	case GBK:
		out, err := simplifiedchinese.GBK.NewDecoder().Bytes(data)
		if err != nil {
			return "", fmt.Errorf("GBK 解码失败: %w", err)
		}
		return string(out), nil
	default:
		return "", fmt.Errorf("未知源编码: %v", src)
	}
}

func decodeUTF16(data []byte, src Encoding) (string, error) {
	if len(data)%2 != 0 {
		return "", fmt.Errorf("UTF-16 字节数为奇数: %d", len(data))
	}
	units := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		if src == UTF16LE {
			units = append(units, uint16(data[i])|uint16(data[i+1])<<8)
		} else {
			units = append(units, uint16(data[i])<<8|uint16(data[i+1]))
		}
	}
	if len(units) > 0 && units[0] == 0xFEFF { // 剥掉 BOM 码元
		units = units[1:]
	}
	rs := utf16.Decode(units)
	if !slices.Equal(utf16.Encode(rs), units) {
		return "", errors.New("UTF-16 含无法配对的孤立代理项")
	}
	return string(rs), nil
}

func encodeText(s string, dst Encoding) ([]byte, error) {
	switch dst {
	case ASCII, UTF8:
		return []byte(s), nil
	case GBK:
		if !gbkCanRepresent(s) {
			return nil, ErrUnrepresentable
		}
		out, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(s))
		if err != nil {
			return nil, fmt.Errorf("GBK 编码失败: %w", err)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("不支持的目标编码: %v", dst)
	}
}

// gbkCanRepresent 通过 编码→解码 回环判断字符串能否被 GBK 无损表示。
func gbkCanRepresent(s string) bool {
	out, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(s))
	if err != nil {
		return false
	}
	back, err := simplifiedchinese.GBK.NewDecoder().Bytes(out)
	if err != nil {
		return false
	}
	return string(back) == s
}
