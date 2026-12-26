package eucstring

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUnencodableError_Error(t *testing.T) {
	t.Parallel()

	err := &UnencodableError{Rune: '①', Offset: 12}
	require.EqualError(t, err, "U+2460 '①' at byte 12 cannot be encoded in EUC-JP")
}

func TestEUCString_ValueUnencodableError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		input  string
		rune   rune
		offset int
	}{
		{"先頭", "😀abc", '😀', 0},
		{"途中", "受付😀メモ", '😀', 6},
		{"末尾", "abc😀", '😀', 3},
		{"最初の字だけを返す", "a😀b🙏", '😀', 1},
		{"U+FFFD は書けない字", "a\uFFFDb", 0xFFFD, 1},
		{"9字はバイト数の違う字に寄せても元の位置で数える", "¢£¬¥—😀", '😀', 11},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := EUCString(tt.input).Value()
			require.Error(t, err)
			require.True(t, errors.Is(err, ErrUnencodable))
			require.False(t, errors.Is(err, ErrInvalidUTF8))

			var ue *UnencodableError
			require.True(t, errors.As(err, &ue))
			require.Equal(t, tt.rune, ue.Rune)
			require.Equal(t, tt.offset, ue.Offset)
			require.Equal(t, string(tt.rune), tt.input[ue.Offset:ue.Offset+len(string(tt.rune))])
			require.Equal(t, fmt.Sprintf("EUCString: failed to convert UTF-8 to EUC-JP: %s", ue.Error()), err.Error())
		})
	}
}

func TestEUCString_ValueInvalidUTF8HasNoUnencodableError(t *testing.T) {
	t.Parallel()

	_, err := EUCString("a\xffb😀").Value()
	require.ErrorIs(t, err, ErrInvalidUTF8)
	var ue *UnencodableError
	require.False(t, errors.As(err, &ue))
}
