// Package eucjp は、PHP 8.5 の mbstring 'EUC-JP' と同じ結果になる EUC-JP ⇔ UTF-8 の変換器です。
//
// 対応表は JIS X 0208 と JIS X 0212 の Unicode の表（JIS0208.TXT、JIS0212.TXT）に、
// PHP と合わせるための 8 点を足したものです。NEC 特殊文字（13区）と
// NEC 選定 IBM 拡張（89–92区）は含みません。
//
// 不正なバイト列の扱いも PHP の mb_convert_encoding（既定の設定）と同じで、
// エラー 1 つを '?' 1 文字に置き換えます。
package eucjp

//go:generate go run ./gen -o tables.go

import (
	"fmt"
	"unicode/utf8"
)

// replacement はデコードできないバイト列の代わりに出力する文字です。
// PHP の mb_substitute_character の既定値と同じです。
const replacement = '?'

// UnencodableError は EUC-JP に変換できない文字があることを表します。
// 不正な UTF-8 のバイトは Rune が utf8.RuneError になります。
// Offset は、その文字が始まる位置の、入力の先頭からのバイト数です。
type UnencodableError struct {
	Rune   rune
	Offset int
}

func (e *UnencodableError) Error() string {
	return fmt.Sprintf("U+%04X cannot be encoded in EUC-JP", e.Rune)
}

// bytestring は string と []byte のどちらも受け取るための制約です。
type bytestring interface{ ~string | ~[]byte }

// decodeStackSize は Decode がスタックに置く作業用バッファの大きさです。
// 出力の上限がこれ以下なら、割り当ては返す文字列の 1 回だけになります。
const decodeStackSize = 128

// Decode は EUC-JP の src 全体を UTF-8 の文字列に変換します。手順は PHP の mb_eucjp_to_wchar と同じです。
// 先頭バイトが 0xA1–0xFE か 0x8E なら次の 1 バイトを、0x8F なら次の 2 バイトを、
// 値に関係なく 1 つの文字として消費します。対応する文字がなければ '?' を 1 つ出します。
// 0x8F の後ろに 2 バイトなく入力が終わるときは、'?' を 1 つ出して残りを捨てます。
func Decode[T bytestring](src T) string {
	i := asciiLen(src)
	if i == len(src) {
		return string(src)
	}

	// 出力が最も長くなるのは EUC-JP の 2 バイトが UTF-8 の 3 バイトになるときで、
	// 入力の 1.5 倍（端数は切り上げ）を超えません。dst はこの上限で用意するので、
	// 以降は dst の残りを調べません。
	rest := len(src) - i
	bound := i + rest + (rest+1)/2
	var stack [decodeStackSize]byte
	dst := stack[:]
	if bound > len(stack) {
		dst = make([]byte, bound)
	}
	n := copy(dst, src[:i])

	for i < len(src) {
		c := src[i]
		if c < 0x80 {
			run := asciiLen(src[i:])
			n += copy(dst[n:], src[i:i+run])
			i += run
			continue
		}
		// u は変換後の文字。0 は対応する文字がないことを表し、'?' を出力する。
		var u uint16
		size := 1
		switch {
		case c == 0x8E:
			if i+1 < len(src) {
				size = 2
				if c2 := src[i+1]; c2 >= 0xA1 && c2 <= 0xDF {
					u = 0xFF61 + uint16(c2-0xA1)
				}
			}
		case c == 0x8F:
			if i+2 >= len(src) {
				size = len(src) - i
				break
			}
			size = 3
			c2, c3 := src[i+1], src[i+2]
			if c2 >= 0xA1 && c2 <= 0xFE && c3 >= 0xA1 && c3 <= 0xFE {
				u = jis0212Decode[int(c2-0xA1)*94+int(c3-0xA1)]
			}
		case c >= 0xA1 && c <= 0xFE:
			if i+1 < len(src) {
				size = 2
				if c2 := src[i+1]; c2 >= 0xA1 && c2 <= 0xFE {
					u = jis0208Decode[int(c-0xA1)*94+int(c2-0xA1)]
				}
			}
		}
		i += size

		switch {
		case u == 0:
			dst[n] = replacement
			n++
		case u < 0x80:
			dst[n] = byte(u)
			n++
		case u < 0x800:
			dst[n], dst[n+1] = 0xC0|byte(u>>6), 0x80|byte(u)&0x3F
			n += 2
		default:
			dst[n], dst[n+1], dst[n+2] = 0xE0|byte(u>>12), 0x80|byte(u>>6)&0x3F, 0x80|byte(u)&0x3F
			n += 3
		}
	}
	return string(dst[:n])
}

// Encode は UTF-8 の s 全体を、PHP の mb_wchar_to_eucjp と同じ表で EUC-JP に変換します。
// 変換できない文字や不正な UTF-8 があると、最初の 1 つを *UnencodableError で返します。
// 空の s には、nil ではない長さ 0 のスライスを返します。
func Encode(s string) ([]byte, error) {
	i := asciiLen(s)
	if i == len(s) {
		dst := make([]byte, len(s))
		copy(dst, s)
		return dst, nil
	}

	// 日本語の文字は UTF-8 の 3 バイトが 2 バイトになるので、ふつうは len(s) で足りる。
	// UTF-8 の 2 バイトが JIS X 0212 の 3 バイトになる文字（é など）が多いときだけ、append が伸ばす。
	dst := make([]byte, i, len(s))
	copy(dst, s[:i])

	for i < len(s) {
		if s[i] < utf8.RuneSelf {
			run := asciiLen(s[i:])
			dst = append(dst, s[i:i+run]...)
			i += run
			continue
		}
		// 日本語の文字の大半を占める UTF-8 の 3 バイトは、ここで直接解く。
		// 後続バイトの形が正しく、U+0800 以上で、表に対応があるものだけを扱う。
		// サロゲート（U+D800–U+DFFF）は表に対応がないので、下の一般の経路でエラーになる。
		if c := s[i]; c&0xF0 == 0xE0 && i+2 < len(s) {
			c1, c2 := s[i+1], s[i+2]
			if c1&0xC0 == 0x80 && c2&0xC0 == 0x80 {
				r := rune(c&0x0F)<<12 | rune(c1&0x3F)<<6 | rune(c2&0x3F)
				if r >= 0x800 {
					if v := lookup(r); v&0x80 != 0 {
						dst = append(dst, byte(v>>8), byte(v))
						i += 3
						continue
					}
				}
			}
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			return nil, &UnencodableError{Rune: utf8.RuneError, Offset: i}
		}
		v := lookup(r)
		switch {
		case v == 0:
			return nil, &UnencodableError{Rune: r, Offset: i}
		case v&0x80 == 0:
			dst = append(dst, 0x8F, byte(v>>8), byte(v)|0x80)
		default:
			dst = append(dst, byte(v>>8), byte(v))
		}
		i += size
	}
	return dst, nil
}

// Encodable は、Unicode のスカラー値 r を EUC-JP に変換できるかを、Encode と同じ表で返します。
func Encodable(r rune) bool {
	if r < utf8.RuneSelf {
		return r >= 0
	}
	return lookup(r) != 0
}

// lookup は Unicode の文字 r（U+0080 以上）に対応する EUC-JP の値を表から引きます。
// r の上位のビットで encodeIndex からブロックを選び、下位 encodeBlockBits ビットでブロックの中の位置を選びます。
// 対応する文字がなければ 0 を返します。値は次のどちらかです。
//   - 下位バイトが 0x80 以上: EUC-JP の 2 バイトそのまま（JIS X 0208 と半角カナ）。
//   - 下位バイトが 0x80 未満: 0x8F に続く 2 バイトのうち、下位バイトの最上位ビットを落としたもの（JIS X 0212）。
func lookup(r rune) uint16 {
	if r > 0xFFFF {
		return 0
	}
	return encodeBlocks[int(encodeIndex[r>>encodeBlockBits])<<encodeBlockBits|int(r)&(1<<encodeBlockBits-1)]
}

// asciiLen は s の先頭から続く ASCII（0x80 未満）のバイト数を返します。
// 8 バイトずつ最上位ビットを調べ、端数と ASCII でないバイトの手前は 1 バイトずつ調べます。
func asciiLen[T bytestring](s T) int {
	i := 0
	for ; i+8 <= len(s); i += 8 {
		w := uint64(s[i]) | uint64(s[i+1])<<8 | uint64(s[i+2])<<16 | uint64(s[i+3])<<24 |
			uint64(s[i+4])<<32 | uint64(s[i+5])<<40 | uint64(s[i+6])<<48 | uint64(s[i+7])<<56
		if w&0x8080808080808080 != 0 {
			break
		}
	}
	for i < len(s) && s[i] < 0x80 {
		i++
	}
	return i
}
