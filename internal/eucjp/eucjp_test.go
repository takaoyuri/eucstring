package eucjp

import (
	"bytes"
	"errors"
	"testing"
	"unicode/utf8"
)

func TestDecode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   []byte
		want string
	}{
		{"ASCII", []byte(`a\~`), `a\~`},
		{"ひらがな", []byte{0xA4, 0xA2}, "あ"},
		{"WAVE DASH", []byte{0xA1, 0xC1}, "\u301C"},
		{"DOUBLE VERTICAL LINE", []byte{0xA1, 0xC2}, "\u2016"},
		{"MINUS SIGN", []byte{0xA1, 0xDD}, "\u2212"},
		{"CENT SIGN", []byte{0xA1, 0xF1}, "\u00A2"},
		{"POUND SIGN", []byte{0xA1, 0xF2}, "\u00A3"},
		{"NOT SIGN", []byte{0xA2, 0xCC}, "\u00AC"},
		{"FULLWIDTH REVERSE SOLIDUS", []byte{0xA1, 0xC0}, "\uFF3C"},
		{"FULLWIDTH YEN SIGN", []byte{0xA1, 0xEF}, "\uFFE5"},
		{"FULLWIDTH MACRON", []byte{0xA1, 0xB1}, "\uFFE3"},
		{"半角カナ", []byte{0x8E, 0xB1, 0x8E, 0xDF}, "ｱﾟ"},
		{"JIS X 0212", []byte{0x8F, 0xB0, 0xA1}, "丂"},
		{"JIS X 0212 のチルダ", []byte{0x8F, 0xA2, 0xB7}, "~"},
		{"NEC特殊文字（13区）", []byte{0xAD, 0xA1}, "?"},
		{"NEC選定IBM拡張（89–92区）", []byte{0xF9, 0xA1, 0xFC, 0xE2}, "??"},
		{"JIS X 0208 の空き", []byte{0xA2, 0xAF}, "?"},
		{"JIS X 0212 の空き", []byte{0x8F, 0xA1, 0xA1}, "?"},
		// 先頭バイトに続く 1 バイトは、範囲外でも ASCII でも一緒に消費する。
		{"2バイト目がASCII", []byte{0xA4, 'A', 'B'}, "?B"},
		{"半角カナの2バイト目が範囲外", []byte{0x8E, 'A', 'B'}, "?B"},
		{"0x8Fの後ろ2バイトがASCII", []byte{0x8F, 'A', 'B', 'C'}, "?C"},
		{"単独の不正バイト", []byte{0x80, 0xA0, 0xFF, 'A'}, "???A"},
		// 入力の終わりで途切れた文字は '?' 1 つにする。0x8F の後ろが足りないときは残りを捨てる。
		{"末尾の先頭バイト", []byte{'A', 0xA4}, "A?"},
		{"末尾の0x8E", []byte{'A', 0x8E}, "A?"},
		{"末尾の0x8Fと1バイト", []byte{'A', 0x8F, 'B'}, "A?"},
		{"空", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := Decode(tt.in); got != tt.want {
				t.Errorf("% X: got %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestEncode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   string
		want []byte // nil は変換できないこと
	}{
		{`a\~`, []byte(`a\~`)},
		{"あ", []byte{0xA4, 0xA2}},
		// 全角と半角の両方を同じバイト列にする。
		{"\u301C", []byte{0xA1, 0xC1}},
		{"\uFF5E", []byte{0xA1, 0xC1}},
		{"\u2016", []byte{0xA1, 0xC2}},
		{"\u2225", []byte{0xA1, 0xC2}},
		{"\u2212", []byte{0xA1, 0xDD}},
		{"\uFF0D", []byte{0xA1, 0xDD}},
		{"\u00A2\u00A3\u00AC", []byte{0xA1, 0xF1, 0xA1, 0xF2, 0xA2, 0xCC}},
		{"\uFFE0\uFFE1\uFFE2", []byte{0xA1, 0xF1, 0xA1, 0xF2, 0xA2, 0xCC}},
		{"\uFF3C", []byte{0xA1, 0xC0}},
		{"\u203E", []byte{0xA1, 0xB1}},
		{"\uFFE5", []byte{0xA1, 0xEF}},
		{"ｱﾟ", []byte{0x8E, 0xB1, 0x8E, 0xDF}},
		{"丂", []byte{0x8F, 0xB0, 0xA1}},
		{"\u00AF", []byte{0x8F, 0xA2, 0xB4}},
		{"№", []byte{0x8F, 0xA2, 0xF1}},
		{"\x00", []byte{0x00}},
		{"\u00A5", nil},
		{"\u2014", nil},
		{"\u00A0", nil},
		{"①", nil},
		{"Ⅰ", nil},
		{"㈱", nil},
		{"髙", nil},
		{"﨑", nil},
		{"😀", nil},
	}
	for _, tt := range tests {
		got, err := Encode(tt.in)
		if tt.want == nil {
			var ue *UnencodableError
			if !errors.As(err, &ue) || ue.Rune != []rune(tt.in)[0] {
				t.Errorf("%q: err = %v, want UnencodableError", tt.in, err)
			}
			continue
		}
		if err != nil || !bytes.Equal(got, tt.want) {
			t.Errorf("%q: got % X, %v, want % X", tt.in, got, err, tt.want)
		}
	}
}

// 不正な UTF-8 は、最初の 1 つを utf8.RuneError として返す。
func TestEncodeInvalidUTF8(t *testing.T) {
	t.Parallel()

	for _, in := range []string{
		"a\xffb",
		"\x80",
		"あ\xE3\x81",        // 途中で終わる 3 バイト
		"\xE3\x81A",        // 後続バイトが足りない
		"\xE0\x82\xA7",     // § (U+00A7) の冗長な 3 バイト
		"\xC0\x80",         // U+0000 の冗長な 2 バイト
		"\xED\xA0\x80",     // サロゲート U+D800
		"\xF4\x90\x80\x80", // U+10FFFF より大きい
	} {
		_, err := Encode(in)
		var ue *UnencodableError
		if !errors.As(err, &ue) || ue.Rune != utf8.RuneError {
			t.Errorf("%q: err = %v, want UnencodableError for utf8.RuneError", in, err)
		}
	}
}
