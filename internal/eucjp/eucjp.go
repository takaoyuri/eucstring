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
	"sync"
	"unicode/utf8"

	"golang.org/x/text/transform"
)

// replacement はデコードできないバイト列の代わりに出力する文字です。
// PHP の mb_substitute_character の既定値と同じです。
const replacement = '?'

// UnencodableError は EUC-JP に変換できない文字があることを表します。
// 不正な UTF-8 のバイトは Rune が utf8.RuneError になります。
type UnencodableError struct {
	Rune rune
}

func (e *UnencodableError) Error() string {
	return fmt.Sprintf("U+%04X cannot be encoded in EUC-JP", e.Rune)
}

// NewDecoder は EUC-JP を UTF-8 に変換する Transformer を返します。
func NewDecoder() transform.Transformer { return decoder{} }

// NewEncoder は UTF-8 を EUC-JP に変換する Transformer を返します。
// 変換できない文字があると *UnencodableError を返します。
func NewEncoder() transform.Transformer { return encoder{} }

type decoder struct{ transform.NopResetter }

// Transform は PHP の mb_eucjp_to_wchar と同じ手順でデコードします。
// 先頭バイトが 0xA1–0xFE か 0x8E なら次の 1 バイトを、0x8F なら次の 2 バイトを、
// 値に関係なく 1 つの文字として消費します。対応する文字がなければ '?' を 1 つ出します。
// 0x8F の後ろに 2 バイトなく入力が終わるときは、'?' を 1 つ出して残りを捨てます。
func (decoder) Transform(dst, src []byte, atEOF bool) (nDst, nSrc int, err error) {
	for nSrc < len(src) {
		c := src[nSrc]
		r, size := rune(replacement), 1
		switch {
		case c < 0x80:
			r = rune(c)
		case c >= 0xA1 && c <= 0xFE || c == 0x8E:
			if nSrc+1 >= len(src) {
				if !atEOF {
					return nDst, nSrc, transform.ErrShortSrc
				}
				break
			}
			size = 2
			c2 := src[nSrc+1]
			if c == 0x8E {
				if c2 >= 0xA1 && c2 <= 0xDF {
					r = 0xFF61 + rune(c2-0xA1)
				}
			} else if c2 >= 0xA1 && c2 <= 0xFE {
				if u := jis0208Decode[int(c-0xA1)*94+int(c2-0xA1)]; u != 0 {
					r = rune(u)
				}
			}
		case c == 0x8F:
			if nSrc+2 >= len(src) {
				if !atEOF {
					return nDst, nSrc, transform.ErrShortSrc
				}
				size = len(src) - nSrc
				break
			}
			size = 3
			c2, c3 := src[nSrc+1], src[nSrc+2]
			if c2 >= 0xA1 && c2 <= 0xFE && c3 >= 0xA1 && c3 <= 0xFE {
				if u := jis0212Decode[int(c2-0xA1)*94+int(c3-0xA1)]; u != 0 {
					r = rune(u)
				}
			}
		}
		if nDst+utf8.RuneLen(r) > len(dst) {
			return nDst, nSrc, transform.ErrShortDst
		}
		nDst += utf8.EncodeRune(dst[nDst:], r)
		nSrc += size
	}
	return nDst, nSrc, nil
}

// encodeOnly は、デコードの表にはないが PHP の 'EUC-JP' がエンコードで受け付ける文字です。
// 値は EUC-JP の 2 バイトです。
var encodeOnly = map[rune]uint32{
	0x203E: 0xA1B1, // ‾ OVERLINE → ￣
	0x2225: 0xA1C2, // ∥ PARALLEL TO → ‖
	0xFF0D: 0xA1DD, // － FULLWIDTH HYPHEN-MINUS → −
	0xFF5E: 0xA1C1, // ～ FULLWIDTH TILDE → 〜
	0xFFE0: 0xA1F1, // ￠ FULLWIDTH CENT SIGN → ¢
	0xFFE1: 0xA1F2, // ￡ FULLWIDTH POUND SIGN → £
	0xFFE2: 0xA2CC, // ￢ FULLWIDTH NOT SIGN → ¬
}

// encodeTable は Unicode から EUC-JP のバイト列（2 バイトか 3 バイトを 1 つの数にしたもの）への表です。
// デコードの表から逆引きで作ります。JIS X 0208 と JIS X 0212 の表に同じ文字はありません。
// 表には JIS X 0212 の 0x8FA2B7 から U+007E が入りますが、Transform は ASCII の文字を
// 表を引く前に 1 バイトで出力するので、この値は使われません。
var encodeTable = sync.OnceValue(func() map[rune]uint32 {
	m := make(map[rune]uint32, 13000)
	for i, u := range jis0208Decode {
		if u != 0 {
			m[rune(u)] = uint32(i/94+0xA1)<<8 | uint32(i%94+0xA1)
		}
	}
	for i, u := range jis0212Decode {
		if _, ok := m[rune(u)]; u != 0 && !ok {
			m[rune(u)] = 0x8F<<16 | uint32(i/94+0xA1)<<8 | uint32(i%94+0xA1)
		}
	}
	for r, v := range encodeOnly {
		m[r] = v
	}
	return m
})

type encoder struct{ transform.NopResetter }

// Transform は PHP の mb_wchar_to_eucjp と同じ表でエンコードします。
func (encoder) Transform(dst, src []byte, atEOF bool) (nDst, nSrc int, err error) {
	table := encodeTable()
	for nSrc < len(src) {
		r, size := rune(src[nSrc]), 1
		var buf [3]byte
		var out []byte
		switch {
		case r < utf8.RuneSelf:
			buf[0] = byte(r)
			out = buf[:1]
		default:
			r, size = utf8.DecodeRune(src[nSrc:])
			if r == utf8.RuneError && size == 1 {
				if !atEOF && !utf8.FullRune(src[nSrc:]) {
					return nDst, nSrc, transform.ErrShortSrc
				}
				return nDst, nSrc, &UnencodableError{Rune: utf8.RuneError}
			}
			if r >= 0xFF61 && r <= 0xFF9F {
				buf[0], buf[1] = 0x8E, byte(r-0xFF61+0xA1)
				out = buf[:2]
				break
			}
			v, ok := table[r]
			if !ok {
				return nDst, nSrc, &UnencodableError{Rune: r}
			}
			if v > 0xFFFF {
				buf[0], buf[1], buf[2] = byte(v>>16), byte(v>>8), byte(v)
				out = buf[:3]
			} else {
				buf[0], buf[1] = byte(v>>8), byte(v)
				out = buf[:2]
			}
		}
		if nDst+len(out) > len(dst) {
			return nDst, nSrc, transform.ErrShortDst
		}
		nDst += copy(dst[nDst:], out)
		nSrc += size
	}
	return nDst, nSrc, nil
}
