package eucstring

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
)

// jisGlyphs は、Value が x/text（WHATWG）の値に寄せて書く7字です。
// 〜 − ‖ ¢ £ ¬ は、JIS X 0208 の対応表（JIS0208.TXT）とWHATWGの対応表とで、同じバイトの Unicode の値が違う字です。
// ‾ は JIS X 0201 の OVERLINE（0x7E）で、全角の ￣ と同じバイトで書きます。
// bytes は、この字を書くEUC-JPのバイトです（PHP 8.5.14 の mb_convert_encoding($s, 'EUC-JP', 'UTF-8') の結果と同じ）。
// whatwg は、bytes を Scan したときの字です。
// 行末のコメントは、bytes を PHP 8.5.14 の mb_convert_encoding($b, 'UTF-8', 'EUC-JP') で読んだときの字です。
var jisGlyphs = []struct {
	jis, whatwg rune
	bytes       []byte
}{
	{0x301C, 0xFF5E, []byte{0xA1, 0xC1}}, // 〜 → ～（PHP: 〜 U+301C）
	{0x2212, 0xFF0D, []byte{0xA1, 0xDD}}, // − → －（PHP: − U+2212）
	{0x2016, 0x2225, []byte{0xA1, 0xC2}}, // ‖ → ∥（PHP: ‖ U+2016）
	{0x00A2, 0xFFE0, []byte{0xA1, 0xF1}}, // ¢ → ￠（PHP: ¢ U+00A2）
	{0x00A3, 0xFFE1, []byte{0xA1, 0xF2}}, // £ → ￡（PHP: £ U+00A3）
	{0x00AC, 0xFFE2, []byte{0xA2, 0xCC}}, // ¬ → ￢（PHP: ¬ U+00AC）
	{0x203E, 0xFFE3, []byte{0xA1, 0xB1}}, // ‾ → ￣（PHP: ￣ U+FFE3）
}

func TestJISGlyphsMatchTable(t *testing.T) {
	t.Parallel()

	require.Len(t, jisSubstitutes, len(jisGlyphs))
	for _, g := range jisGlyphs {
		require.Equalf(t, g.whatwg, jisSubstitutes[g.jis], "U+%04X", g.jis)
	}
}

func TestEUCString_ValueJISGlyphs(t *testing.T) {
	t.Parallel()

	for _, g := range jisGlyphs {
		t.Run(string(g.jis), func(t *testing.T) {
			t.Parallel()

			// JIS側の値を Value に直接渡す
			got, err := EUCString(string(g.jis)).Value()
			require.NoError(t, err)
			require.Equal(t, g.bytes, got)

			// WHATWG側の値も同じバイトになる
			got, err = EUCString(string(g.whatwg)).Value()
			require.NoError(t, err)
			require.Equal(t, g.bytes, got)

			// ReplaceUnsupported を通しても同じバイトになる
			replaced, unsupported := ReplaceUnsupported(string(g.jis))
			require.Nil(t, unsupported)
			require.Equal(t, string(g.whatwg), replaced)
			got, err = EUCString(replaced).Value()
			require.NoError(t, err)
			require.Equal(t, g.bytes, got)

			// DBのバイトを読むとWHATWG側の値になり、書き戻すと元のバイトになる
			var scanned EUCString
			require.NoError(t, scanned.Scan(g.bytes))
			require.Equal(t, EUCString(string(g.whatwg)), scanned)
			got, err = scanned.Value()
			require.NoError(t, err)
			require.Equal(t, g.bytes, got)
		})
	}
}

// JIS側の値を書いて読み直すと、入力とは違うWHATWG側の値になる（Scan と ScanText のどちらでも）。
func TestEUCString_RoundTripJISGlyphsReadsWHATWG(t *testing.T) {
	t.Parallel()

	for _, g := range jisGlyphs {
		t.Run(string(g.jis), func(t *testing.T) {
			t.Parallel()

			input := EUCString("a" + string(g.jis) + "b")
			written, err := input.Value()
			require.NoError(t, err)

			want := EUCString("a" + string(g.whatwg) + "b")
			var scanned EUCString
			require.NoError(t, scanned.Scan(written))
			require.Equal(t, want, scanned)
			require.NotEqual(t, input, scanned)

			var scannedText EUCString
			require.NoError(t, scannedText.ScanText(pgtype.Text{String: string(written.([]byte)), Valid: true}))
			require.Equal(t, want, scannedText)

			// 比べる前に ReplaceUnsupported を通すと、入力と読み直した値が一致する
			replaced, _ := ReplaceUnsupported(string(input))
			require.Equal(t, string(scanned), replaced)
		})
	}
}

// 〜 を含む値の保存と、〜 を含む値を鍵にした検索が、ErrUnencodable で失敗しないこと。
func TestEUCString_ValueWaveDash(t *testing.T) {
	t.Parallel()

	// 保存前の検査で Value を直接呼ぶ経路
	got, err := EUCString("12月29日〜1月3日").Value()
	require.NoError(t, err)
	want, err := utf8ToEUCJP("12月29日～1月3日")
	require.NoError(t, err)
	require.Equal(t, want, got)

	// sqlc の引数として pgx がエンコードする経路
	v := EUCString("a〜b")
	buf, err := pgtype.NewMap().Encode(pgtype.TextOID, pgtype.TextFormatCode, &v, nil)
	require.NoError(t, err)
	require.Equal(t, []byte{'a', 0xA1, 0xC1, 'b'}, buf)

	// ReplaceUnsupported で置き換えて保存した値と、置き換えない鍵が同じバイトになる
	replaced, _ := ReplaceUnsupported("a〜b")
	saved, err := EUCString(replaced).Value()
	require.NoError(t, err)
	key, err := EUCString("a〜b").Value()
	require.NoError(t, err)
	require.Equal(t, saved, key)
}

func TestEUCString_ValueStillUnencodable(t *testing.T) {
	t.Parallel()

	// 7字以外の変換できない文字は、ReplaceUnsupported の対応表にあってもエラーになる
	// 7字は寄せて書けるので、エラーの字と位置は7字の後ろの字を指す
	tests := []struct {
		input  string
		rune   rune
		offset int
	}{
		{"😀", '😀', 0},
		{"\u2014", 0x2014, 0},
		{"\u00A5", 0x00A5, 0},
		{"\u00A0", 0x00A0, 0},
		{"〜😀", '😀', 3},
		{"−\u2014", 0x2014, 3},
		{"¢\u00A5", 0x00A5, 2},
	}
	for _, tt := range tests {
		_, err := EUCString(tt.input).Value()
		require.ErrorIsf(t, err, ErrUnencodable, "%q", tt.input)
		var ue *UnencodableError
		require.ErrorAsf(t, err, &ue, "%q", tt.input)
		require.Equalf(t, UnencodableError{Rune: tt.rune, Offset: tt.offset}, *ue, "%q", tt.input)
	}
}

// 7字以外の全スカラーで、Value の結果が x/text の EUC-JP（utf8ToEUCJP）と同じであること。
func TestEUCString_ValueOtherRunesUnchanged(t *testing.T) {
	if testing.Short() {
		t.Skip("全スカラーを回す")
	}
	t.Parallel()

	encodable, unencodable := 0, 0
	for r := rune(0); r <= 0x10FFFF; r++ {
		if r >= 0xD800 && r <= 0xDFFF {
			continue
		}
		if _, ok := jisSubstitutes[r]; ok {
			continue
		}
		got, gotErr := encodeEUCJP(string(r))
		want, wantErr := utf8ToEUCJP(string(r))
		if (gotErr == nil) != (wantErr == nil) || string(got) != string(want) {
			t.Fatalf("U+%04X: got %X %v, want %X %v", r, got, gotErr, want, wantErr)
		}
		if wantErr == nil {
			encodable++
		} else {
			unencodable++
		}
	}
	t.Logf("変換できる=%d 変換できない=%d", encodable, unencodable)
}
