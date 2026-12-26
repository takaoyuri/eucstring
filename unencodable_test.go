package eucstring

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

func TestUnencodable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  []rune
	}{
		{"空文字列", "", nil},
		{"すべて書ける", "受付テスト①髙橋 ～－ abc", nil},
		{"9字は含めない", "〜−‖¢£¬‾¥—", nil},
		{"絵文字", "よろしく😀お願いします🙏", []rune{'😀', '🙏'}},
		{"重複は最初の1回だけ", "😀a😀b🙏😀", []rune{'😀', '🙏'}},
		{"ReplaceUnsupported だけが寄せる NO-BREAK SPACE は含める", "\u2014\u00A5\u00A0", []rune{0x00A0}},
		{"9字と書けない字の混在", "10時〜12時😀−¥100—", []rune{'😀'}},
		{"不正なUTF-8は U+FFFD", "a\xffb", []rune{utf8.RuneError}},
		{"不正なUTF-8と U+FFFD は同じ扱い", "\xff\uFFFD", []rune{utf8.RuneError}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tt.want, Unencodable(tt.input))
			requireUnencodableMatchesValue(t, tt.input)
		})
	}
}

// requireUnencodableMatchesValue は、Unencodable と Value（EUC-JPモード）の判定が一致することを確かめます。
func requireUnencodableMatchesValue(t *testing.T, s string) {
	t.Helper()

	got := Unencodable(s)
	_, err := EUCString(s).Value()
	if got == nil {
		require.NoErrorf(t, err, "%q", s)
		return
	}
	require.Errorf(t, err, "%q: Unencodable=%q", s, got)
	if !utf8.ValidString(s) {
		require.ErrorIs(t, err, ErrInvalidUTF8)
		return
	}
	var ue *UnencodableError
	require.Truef(t, errors.As(err, &ue), "%q", s)
	require.Equalf(t, got[0], ue.Rune, "%q", s)
	require.Truef(t, strings.HasPrefix(s[ue.Offset:], string(ue.Rune)), "%q: offset %d", s, ue.Offset)
}

// 全スカラーで、Unencodable と Value の判定が一致すること。9字は Unencodable に含まれないこと。
func TestUnencodable_AllScalarsMatchValue(t *testing.T) {
	if testing.Short() {
		t.Skip("全スカラーを回す")
	}
	t.Parallel()

	encodable, unencodable := 0, 0
	for r := rune(0); r <= 0x10FFFF; r++ {
		if r >= 0xD800 && r <= 0xDFFF {
			continue
		}
		s := string(r)
		got := Unencodable(s)
		_, err := EUCString(s).Value()
		if got == nil {
			if err != nil {
				t.Fatalf("U+%04X: Unencodable は nil だが Value は %v", r, err)
			}
			encodable++
			continue
		}
		if err == nil || len(got) != 1 || got[0] != r {
			t.Fatalf("U+%04X: Unencodable=%q Value=%v", r, got, err)
		}
		unencodable++
	}
	for r := range jisSubstitutes {
		require.Nil(t, Unencodable(string(r)))
	}
	t.Logf("書ける=%d 書けない=%d", encodable, unencodable)
}

func FuzzUnencodable(f *testing.F) {
	for _, seed := range []string{"", "テスト", "〜😀", "a\xffb", "¢£¬😀", "\u00A0\u2014", "①髙"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		requireUnencodableMatchesValue(t, s)

		// 重複がなく、どれも Value で書けない文字であること
		got := Unencodable(s)
		seen := map[rune]bool{}
		for _, r := range got {
			require.False(t, seen[r], "重複: %q", r)
			seen[r] = true
			require.NotNil(t, Unencodable(string(r)))
		}
	})
}
