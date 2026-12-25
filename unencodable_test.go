package eucstring

import (
	"errors"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

func TestEUCString_ValueUnencodableError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		value  EUCString
		rune   rune
		offset int
	}{
		{name: "先頭", value: "①あ", rune: '①', offset: 0},
		{name: "ASCIIの後ろ", value: "abc😀", rune: '😀', offset: 3},
		{name: "日本語の後ろ", value: "あいう㈱", rune: '㈱', offset: 9},
		// é（2バイト→JIS X 0212）、丂（3バイト→JIS X 0212）、ｱ（半角カナ）の後ろ。
		{name: "JIS X 0212と半角カナの後ろ", value: "aé丂ｱ¥", rune: '¥', offset: 9},
		{name: "最初の1文字だけを返す", value: "x髙①", rune: '髙', offset: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := tt.value.Value()
			require.ErrorIs(t, err, ErrUnencodable)
			require.NotErrorIs(t, err, ErrInvalidUTF8)

			var ue *UnencodableError
			require.ErrorAs(t, err, &ue)
			require.Equal(t, tt.rune, ue.Rune)
			require.Equal(t, tt.offset, ue.Offset)
			require.Equal(t, string(tt.rune), string(tt.value)[ue.Offset:ue.Offset+utf8.RuneLen(ue.Rune)])
		})
	}
}

func TestEUCString_ValueUnencodableErrorMessage(t *testing.T) {
	t.Parallel()

	_, err := EUCString("あ①").Value()
	require.EqualError(t, err, "EUCString: failed to convert UTF-8 to EUC-JP: U+2460 cannot be encoded in EUC-JP")

	var ue *UnencodableError
	require.ErrorAs(t, err, &ue)
	require.EqualError(t, ue, "U+2460 cannot be encoded in EUC-JP")
}

// 不正なUTF-8では UnencodableError を返さない。
func TestEUCString_ValueInvalidUTF8NotUnencodableError(t *testing.T) {
	t.Parallel()

	for _, s := range []string{"\xff", "①\xff"} {
		_, err := EUCString(s).Value()
		var ue *UnencodableError
		require.Falsef(t, errors.As(err, &ue), "%q", s)
	}
}

func TestUnencodable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		s    string
		want []rune
	}{
		{name: "NEC特殊文字とIBM拡張文字", s: "①㈱髙﨑", want: []rune{'①', '㈱', '髙', '﨑'}},
		{name: "円記号、EM DASH、NO-BREAK SPACE", s: "¥—\u00A0", want: []rune{'¥', '—', '\u00A0'}},
		{name: "CJK互換漢字", s: "\uF900\uFA30", want: []rune{'\uF900', '\uFA30'}},
		{name: "絵文字", s: "A😀B", want: []rune{'😀'}},
		{name: "重複を除いて出現順", s: "髙あ①髙い①﨑", want: []rune{'髙', '①', '﨑'}},
		{name: "JIS X 0208、JIS X 0212、半角カナ", s: "東京〜－丂éｱ~\\", want: nil},
		{name: "ASCIIだけ", s: "ABC-1234", want: nil},
		{name: "空文字列", s: "", want: nil},
		{name: "不正なUTF-8だけ", s: "\xff\xE3\x81", want: nil},
		{name: "不正なUTF-8は読み飛ばす", s: "\xff①あ\xE3\x81㈱", want: []rune{'①', '㈱'}},
		{name: "サロゲートの符号化は不正なUTF-8", s: "\xED\xA0\x80", want: nil},
		{name: "正しく符号化されたU+FFFD", s: "\uFFFD", want: []rune{'\uFFFD'}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tt.want, Unencodable(tt.s))
		})
	}
}

// Unencodable の判定は、すべてのスカラー値で Value が ErrUnencodable を返すかと一致する。
func TestUnencodableMatchesValue(t *testing.T) {
	t.Parallel()

	var n int
	for r := rune(0); r <= utf8.MaxRune; r++ {
		if !utf8.ValidRune(r) {
			continue
		}
		s := string(r)
		_, err := EUCString(s).Value()
		if err != nil && !errors.Is(err, ErrUnencodable) {
			t.Fatalf("U+%04X: 予期しないエラー %v", r, err)
		}
		got := Unencodable(s)
		if want := errors.Is(err, ErrUnencodable); want != (got != nil) {
			t.Errorf("U+%04X: Value の ErrUnencodable = %v, Unencodable = %q", r, want, got)
		} else if got != nil && (len(got) != 1 || got[0] != r) {
			t.Errorf("U+%04X: Unencodable = %q, want [%q]", r, got, r)
		}
		if got == nil {
			n++
		}
	}
	// 書ける文字の数: ASCII 128 + 半角カナ 63 + JIS X 0208 6879 + JIS X 0212 6067 + 書き込みだけの 7、
	// から ASCII と JIS X 0212 の両方にある ~ U+007E の 1 を引いたもの。
	require.Equal(t, 13143, n)
}
