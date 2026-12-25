package eucjp

import (
	"bytes"
	"errors"
	"testing"
	"unicode/utf8"

	"golang.org/x/text/transform"
)

func decode(t *testing.T, in []byte) string {
	t.Helper()
	out, _, err := transform.Bytes(NewDecoder(), in)
	if err != nil {
		t.Fatalf("% X: %v", in, err)
	}
	return string(out)
}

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
			if got := decode(t, tt.in); got != tt.want {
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
		got, _, err := transform.String(NewEncoder(), tt.in)
		if tt.want == nil {
			var ue *UnencodableError
			if !errors.As(err, &ue) || ue.Rune != []rune(tt.in)[0] {
				t.Errorf("%q: err = %v, want UnencodableError", tt.in, err)
			}
			continue
		}
		if err != nil || got != string(tt.want) {
			t.Errorf("%q: got % X, %v, want % X", tt.in, got, err, tt.want)
		}
	}
}

func TestEncodeInvalidUTF8(t *testing.T) {
	t.Parallel()

	_, _, err := transform.String(NewEncoder(), "a\xffb")
	var ue *UnencodableError
	if !errors.As(err, &ue) || ue.Rune != utf8.RuneError {
		t.Errorf("err = %v, want UnencodableError for utf8.RuneError", err)
	}
}

// transformInPieces は src を chunk バイトずつ渡し、dst を dstSize バイトずつ用意して変換する。
// 一度に変換した結果と同じになることで、ErrShortSrc と ErrShortDst の扱いを確かめる。
func transformInPieces(t *testing.T, tr transform.Transformer, src []byte, chunk, dstSize int) ([]byte, error) {
	t.Helper()
	var out []byte
	dst := make([]byte, dstSize)
	pending := []byte{}
	for i := 0; ; {
		end := min(i+chunk, len(src))
		pending = append(pending, src[i:end]...)
		i = end
		atEOF := i == len(src)
		for {
			nDst, nSrc, err := tr.Transform(dst, pending, atEOF)
			out = append(out, dst[:nDst]...)
			pending = pending[nSrc:]
			switch {
			case errors.Is(err, transform.ErrShortDst):
				if nDst == 0 && nSrc == 0 {
					t.Fatalf("no progress with dst of %d bytes", dstSize)
				}
				continue
			case errors.Is(err, transform.ErrShortSrc):
				if atEOF {
					t.Fatal("ErrShortSrc at EOF")
				}
			case err != nil:
				return out, err
			}
			break
		}
		if atEOF {
			if len(pending) != 0 {
				t.Fatalf("%d bytes left at EOF", len(pending))
			}
			return out, nil
		}
	}
}

func TestDecodeInPieces(t *testing.T) {
	t.Parallel()

	var src []byte
	for _, in := range decodeInputs() {
		src = append(src, in...)
	}
	want, _, err := transform.Bytes(NewDecoder(), src)
	if err != nil {
		t.Fatal(err)
	}
	for _, chunk := range []int{1, 2, 3, 7} {
		got, err := transformInPieces(t, NewDecoder(), src, chunk, 4)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("chunk %d: result differs", chunk)
		}
	}
}

func TestEncodeInPieces(t *testing.T) {
	t.Parallel()

	src := []byte("テスト〜‾丂ｱﾟabc№")
	want, _, err := transform.Bytes(NewEncoder(), src)
	if err != nil {
		t.Fatal(err)
	}
	for _, chunk := range []int{1, 2, 3} {
		got, err := transformInPieces(t, NewEncoder(), src, chunk, 3)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("chunk %d: got % X, want % X", chunk, got, want)
		}
	}

	_, err = transformInPieces(t, NewEncoder(), []byte("あ①"), 1, 3)
	var ue *UnencodableError
	if !errors.As(err, &ue) || ue.Rune != '①' {
		t.Errorf("err = %v, want UnencodableError for ①", err)
	}
}
