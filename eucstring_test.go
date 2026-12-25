package eucstring

import (
	"database/sql/driver"
	"encoding/json"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
)

var _ pgtype.TextScanner = (*EUCString)(nil)

func TestEUCString_MarshalJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value EUCString
	}{
		{
			name:  "通常文字列",
			value: EUCString("テスト文字列"),
		},
		{
			name:  "ダブルクォートを含む",
			value: EUCString(`テスト"文字列"`),
		},
		{
			name:  "改行を含む",
			value: EUCString("1行目\n2行目"),
		},
		{
			name:  "バックスラッシュを含む",
			value: EUCString(`C:\tmp\test.txt`),
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := tt.value.MarshalJSON()
			require.NoError(t, err)

			want, err := json.Marshal(string(tt.value))
			require.NoError(t, err)

			require.JSONEq(t, string(want), string(got))
			require.Equal(t, string(want), string(got))
		})
	}
}

func TestEUCString_UnmarshalJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		data string
		want EUCString
	}{
		{
			name: "normal string",
			data: `"テスト文字列"`,
			want: EUCString("テスト文字列"),
		},
		{
			name: "escaped quote",
			data: `"テスト\"文字列"`,
			want: EUCString(`テスト"文字列`),
		},
		{
			name: "escaped newline",
			data: `"1行目\n2行目"`,
			want: EUCString("1行目\n2行目"),
		},
		{
			name: "unicode escape",
			data: `"\u30c6\u30b9\u30c8"`,
			want: EUCString("テスト"),
		},
		{
			name: "null",
			data: `null`,
			want: EUCString(""),
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var got EUCString
			err := got.UnmarshalJSON([]byte(tt.data))
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestEUCString_Scan(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		src  any
		want EUCString
	}{
		{
			name: "nil",
			src:  nil,
			want: EUCString(""),
		},
		{
			name: "EUC-JP bytes",
			src:  []byte{0xa4, 0xc6, 0xa4, 0xb9, 0xa4, 0xc8},
			want: EUCString("てすと"),
		},
		{
			name: "EUC-JP string",
			src:  string([]byte{0xa4, 0xc6, 0xa4, 0xb9, 0xa4, 0xc8}),
			want: EUCString("てすと"),
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var got EUCString
			err := got.Scan(tt.src)
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestEUCString_ScanUnsupportedType(t *testing.T) {
	t.Parallel()

	var got EUCString
	err := got.Scan(123)
	require.Error(t, err)
	// 型の誤りは呼び出し側の不具合なので、値のエラーとは区別する
	require.NotErrorIs(t, err, ErrInvalidUTF8)
	require.NotErrorIs(t, err, ErrUnencodable)
}

func TestEUCString_ScanText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		src  pgtype.Text
		want EUCString
	}{
		{
			name: "null",
			src:  pgtype.Text{Valid: false},
			want: EUCString(""),
		},
		{
			name: "EUC-JP text",
			src: pgtype.Text{
				String: string([]byte{0xa4, 0xc6, 0xa4, 0xb9, 0xa4, 0xc8}),
				Valid:  true,
			},
			want: EUCString("てすと"),
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var got EUCString
			err := got.ScanText(tt.src)
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestEUCString_Value(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value EUCString
		want  driver.Value
	}{
		{
			name:  "normal string",
			value: EUCString("てすと"),
			want:  []byte{0xa4, 0xc6, 0xa4, 0xb9, 0xa4, 0xc8},
		},
		{
			name:  "empty string",
			value: EUCString(""),
			want:  []byte{},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := tt.value.Value()
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestEUCString_ValueUnsupportedRune(t *testing.T) {
	t.Parallel()

	_, err := EUCString("😀").Value()
	require.ErrorIs(t, err, ErrUnencodable)
	require.NotErrorIs(t, err, ErrInvalidUTF8)
	require.EqualError(t, err, "EUCString: failed to convert UTF-8 to EUC-JP: U+1F600 '😀' at byte 0 cannot be encoded in EUC-JP")
}

func TestEUCString_ValueInvalidUTF8(t *testing.T) {
	t.Parallel()

	_, err := EUCString(string([]byte{0xff})).Value()
	require.ErrorIs(t, err, ErrInvalidUTF8)
	require.NotErrorIs(t, err, ErrUnencodable)
	require.EqualError(t, err, "EUCString: value is not valid UTF-8")
}

// EUC-JPとして不正なバイト列は U+FFFD として読み、そのまま書き戻すと ErrUnencodable になる。
func TestEUCString_ScanInvalidBytesThenValue(t *testing.T) {
	t.Parallel()

	for _, data := range [][]byte{{0xFF}, {'a', 0xA2, 0xAF, 'b'}, {0x8F, 0xA1, 0xA1}} {
		var got EUCString
		require.NoError(t, got.Scan(data))
		require.Contains(t, string(got), "\uFFFD")

		_, err := got.Value()
		require.ErrorIs(t, err, ErrUnencodable)
		var ue *UnencodableError
		require.ErrorAs(t, err, &ue)
		require.Equal(t, rune(0xFFFD), ue.Rune)

		replaced, unsupported := ReplaceUnsupported(string(got))
		require.Equal(t, []rune{0xFFFD}, unsupported)
		_, err = EUCString(replaced).Value()
		require.NoError(t, err)
	}
}
