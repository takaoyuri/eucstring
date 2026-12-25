package eucstring

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

func TestReplaceUnsupported(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		input           string
		want            string
		wantUnsupported []rune
	}{
		{
			name:  "置換なし",
			input: "受付テスト 〜－―∥￠￡￢￥￣‾ ～−‖¢£¬ abc\t\n",
			want:  "受付テスト 〜－―∥￠￡￢￥￣‾ ～−‖¢£¬ abc\t\n",
		},
		{
			name:  "空文字列",
			input: "",
			want:  "",
		},
		{
			name:  "WAVE DASHは置き換えずに変換できる",
			input: "10時〜12時",
			want:  "10時〜12時",
		},
		{
			name:  "対応表の全文字",
			input: "\u2014\u00A5\u00A0\uFFE4\u301D\u301F\uFF02\uFF07",
			want:  "\u2015\uFFE5\u0020\u00A6\u201C\u201D\u0022\u0027",
		},
		{
			name:  "NO-BREAK SPACE",
			input: "受付\u00A0メモ",
			want:  "受付 メモ",
		},
		{
			name:            "絵文字",
			input:           "よろしく😀お願いします🙏",
			want:            "よろしく?お願いします?",
			wantUnsupported: []rune{'😀', '🙏'},
		},
		{
			name:            "NEC特殊文字とIBM拡張文字",
			input:           "①髙橋㈱",
			want:            "??橋?",
			wantUnsupported: []rune{'①', '髙', '㈱'},
		},
		{
			name:            "同じ文字は重複せずに返す",
			input:           "😀a😀",
			want:            "?a?",
			wantUnsupported: []rune{'😀'},
		},
		{
			name:            "対応表の変換と?置換の混在",
			input:           "\u00A5😀\u2014\u00A0",
			want:            "\uFFE5?\u2015 ",
			wantUnsupported: []rune{'😀'},
		},
		{
			name:            "不正なUTF-8",
			input:           "a\xffb",
			want:            "a?b",
			wantUnsupported: []rune{utf8.RuneError},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, unsupported := ReplaceUnsupported(tt.input)
			require.Equal(t, tt.want, got)
			require.Equal(t, tt.wantUnsupported, unsupported)

			_, err := utf8ToEUCJP(got)
			require.NoError(t, err)
		})
	}
}

func TestReplaceUnsupported_ManyDistinctRunes(t *testing.T) {
	t.Parallel()

	// 私用面のU+F0000〜U+FFFFDはEUC-JPに変換できないため、すべて '?' に置き換わる。
	var input strings.Builder
	var want []rune
	for r := rune(0xF0000); r <= 0xFFFFD; r++ {
		input.WriteRune(r)
		want = append(want, r)
	}
	// 2回目の出現は戻り値に重複して含めない。
	input.WriteRune(0xF0000)
	input.WriteRune(0xFFFFD)

	got, unsupported := ReplaceUnsupported(input.String())
	require.Equal(t, strings.Repeat("?", len(want)+2), got)
	require.Equal(t, want, unsupported)
}

func TestReplaceUnsupported_ValueSucceeds(t *testing.T) {
	t.Parallel()

	_, err := EUCString("¥😀").Value()
	require.Error(t, err, "Valueは変換できない文字があるとエラーになる")

	got, _ := ReplaceUnsupported("¥😀")
	_, err = EUCString(got).Value()
	require.NoError(t, err)
}

func TestEUCJPSubstitutes(t *testing.T) {
	t.Parallel()

	for from, to := range eucJPSubstitutes {
		_, err := utf8ToEUCJP(string(from))
		require.Errorf(t, err, "U+%04X はEUC-JPに変換できるため対応表は不要", from)

		_, err = utf8ToEUCJP(string(to))
		require.NoErrorf(t, err, "U+%04X の変換先 U+%04X はEUC-JPに変換できる必要がある", from, to)
	}
}

func FuzzReplaceUnsupported(f *testing.F) {
	for _, seed := range []string{"", "テスト", "\u00A5😀", "a\xffb", "\u00A0\u2014", "①\uFFE4"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		got, unsupported := ReplaceUnsupported(s)
		_, err := utf8ToEUCJP(got)
		require.NoError(t, err)
		if unsupported == nil {
			require.Equal(t, utf8.RuneCountInString(s), utf8.RuneCountInString(got))
		}
	})
}
