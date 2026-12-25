package eucstring

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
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
	require.EqualError(t, err, "EUCString: failed to convert UTF-8 to EUC-JP: U+1F600 cannot be encoded in EUC-JP")
}

// PHP 8.5のmbstring 'EUC-JP'と同じく、NEC特殊文字とIBM拡張文字は変換できない。
func TestEUCString_ValueNECAndIBMExtensions(t *testing.T) {
	t.Parallel()

	for _, s := range []string{"①", "Ⅰ", "㈱", "髙", "﨑"} {
		_, err := EUCString(s).Value()
		require.ErrorIsf(t, err, ErrUnencodable, "%q", s)
	}
}

// 値をPHP 8.5のmbstring 'EUC-JP'と同じバイト列に変換する。
func TestEUCString_ValueLikePHP(t *testing.T) {
	t.Parallel()

	tests := []struct {
		value EUCString
		want  []byte
	}{
		{value: "〜", want: []byte{0xA1, 0xC1}},
		{value: "～", want: []byte{0xA1, 0xC1}},
		{value: "−", want: []byte{0xA1, 0xDD}},
		{value: "‾", want: []byte{0xA1, 0xB1}},
		{value: "丂", want: []byte{0x8F, 0xB0, 0xA1}},
		{value: "ｱ", want: []byte{0x8E, 0xB1}},
	}
	for _, tt := range tests {
		got, err := tt.value.Value()
		require.NoErrorf(t, err, "%q", tt.value)
		require.Equalf(t, tt.want, got, "%q", tt.value)
	}
}

// DBの値をPHP 8.5のmbstring 'EUC-JP'と同じ文字列に変換する。不正なバイト列はエラーにせず '?' に置き換える。
func TestEUCString_ScanLikePHP(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		src  []byte
		want EUCString
	}{
		{name: "WAVE DASH", src: []byte{0xA1, 0xC1}, want: "〜"},
		{name: "NEC特殊文字は読めない", src: []byte{0xAD, 0xA1}, want: "?"},
		{name: "IBM拡張文字は読めない", src: []byte{0xFC, 0xE2}, want: "?"},
		{name: "不正な2バイト目は次のASCIIも消費する", src: []byte{0xA4, 0x41, 0x42}, want: "?B"},
		{name: "末尾で途切れた文字", src: []byte{0x41, 0xA4}, want: "A?"},
	}
	for _, tt := range tests {
		var got EUCString
		require.NoErrorf(t, got.Scan(tt.src), tt.name)
		require.Equalf(t, tt.want, got, tt.name)
	}
}

func TestEUCString_ValueInvalidUTF8(t *testing.T) {
	t.Parallel()

	_, err := EUCString(string([]byte{0xff})).Value()
	require.ErrorIs(t, err, ErrInvalidUTF8)
	require.NotErrorIs(t, err, ErrUnencodable)
	require.EqualError(t, err, "EUCString: value is not valid UTF-8")
}

// 変換できない文字と不正なUTF-8の両方があるときは、順序に関係なく ErrInvalidUTF8 になる。
func TestEUCString_ValueErrorPrecedence(t *testing.T) {
	for _, s := range []string{"①\xff", "\xff①", "あ①い\xE3\x81"} {
		_, err := EUCString(s).Value()
		if !errors.Is(err, ErrInvalidUTF8) || errors.Is(err, ErrUnencodable) {
			t.Errorf("%q: err = %v, want ErrInvalidUTF8", s, err)
		}
	}
	v, err := EUCString("").Value()
	if b, ok := v.([]byte); err != nil || !ok || b == nil || len(b) != 0 {
		t.Errorf("空文字列: got %#v, %v, want 空で nil でない []byte", v, err)
	}
}
