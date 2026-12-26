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
			input: "受付テスト①髙橋 ～－―∥￠￡￢￥￣ abc\t\n",
			want:  "受付テスト①髙橋 ～－―∥￠￡￢￥￣ abc\t\n",
		},
		{
			name:  "空文字列",
			input: "",
			want:  "",
		},
		{
			name:  "WAVE DASH",
			input: "10時〜12時",
			want:  "10時～12時",
		},
		{
			name:  "対応表の全文字",
			input: "\u301C\u2212\u2014\u2016\u00A2\u00A3\u00AC\u00A5\u203E\u00A0",
			want:  "\uFF5E\uFF0D\u2015\u2225\uFFE0\uFFE1\uFFE2\uFFE5\uFFE3\u0020",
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
			name:            "同じ文字は重複せずに返す",
			input:           "😀a😀",
			want:            "?a?",
			wantUnsupported: []rune{'😀'},
		},
		{
			name:            "対応表の変換と?置換の混在",
			input:           "\u301C😀\u2212\u00A0",
			want:            "\uFF5E?\uFF0D ",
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

	_, err := EUCString("〜😀").Value()
	require.Error(t, err, "Valueの既存動作は変換できない文字でエラーになる")

	got, _ := ReplaceUnsupported("〜😀")
	_, err = EUCString(got).Value()
	require.NoError(t, err)
}

func TestSubstituteTables(t *testing.T) {
	t.Parallel()

	for _, table := range []map[rune]rune{jisSubstitutes, extraSubstitutes} {
		for from, to := range table {
			_, err := utf8ToEUCJP(string(from))
			require.Errorf(t, err, "U+%04X はEUC-JPに変換できるため対応表は不要", from)

			_, err = utf8ToEUCJP(string(to))
			require.NoErrorf(t, err, "U+%04X の変換先 U+%04X はEUC-JPに変換できる必要がある", from, to)
		}
	}
	for from := range jisSubstitutes {
		_, ok := extraSubstitutes[from]
		require.Falsef(t, ok, "U+%04X が2つの対応表にある", from)
	}
}

// ReplaceUnsupported が使う置き換えの組は、Value が寄せる9字と NO-BREAK SPACE の10組であること。
func TestReplaceUnsupported_Pairs(t *testing.T) {
	t.Parallel()

	want := map[rune]rune{
		0x301C: 0xFF5E,
		0x2212: 0xFF0D,
		0x2016: 0x2225,
		0x00A2: 0xFFE0,
		0x00A3: 0xFFE1,
		0x00AC: 0xFFE2,
		0x203E: 0xFFE3,
		0x00A5: 0xFFE5,
		0x2014: 0x2015,
		0x00A0: 0x0020,
	}
	got := map[rune]rune{}
	for _, table := range []map[rune]rune{jisSubstitutes, extraSubstitutes} {
		for from, to := range table {
			got[from] = to
		}
	}
	require.Equal(t, want, got)
	for from, to := range want {
		replaced, unsupported := ReplaceUnsupported(string(from))
		require.Nilf(t, unsupported, "U+%04X", from)
		require.Equalf(t, string(to), replaced, "U+%04X", from)
	}
}

func FuzzReplaceUnsupported(f *testing.F) {
	for _, seed := range []string{"", "テスト", "\u301C😀", "a\xffb", "\u00A0\u2014"} {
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
