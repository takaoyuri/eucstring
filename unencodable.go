package eucstring

import (
	"fmt"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/japanese"
)

// UnencodableError は、EUC-JPに変換できない文字のうち最初のものを表します（Value、EUC-JPモード）。
// Value が返すエラーから errors.As で取り出せます。そのエラーは errors.Is(err, ErrUnencodable) も満たします。
type UnencodableError struct {
	// Rune は変換できない最初の文字です。
	Rune rune
	// Offset は、その文字が始まる位置の、値の先頭からのバイト数です。
	Offset int
}

// Error は文字と位置を含むメッセージを返します。例: U+2460 '①' at byte 12 cannot be encoded in EUC-JP
func (e *UnencodableError) Error() string {
	return fmt.Sprintf("%U %q at byte %d cannot be encoded in EUC-JP", e.Rune, e.Rune, e.Offset)
}

// runeEncoder は1文字ずつ、Value でEUC-JPに変換できるかを判定します。
// x/text のEUC-JPの変換は文字ごとに独立しているため、文字列全体の変換の成否は、各文字の判定の積と一致します。
type runeEncoder struct {
	enc *encoding.Encoder
}

func newRuneEncoder() runeEncoder {
	return runeEncoder{enc: japanese.EUCJP.NewEncoder()}
}

// encodable は r を Value で書けるかを返します。jisSubstitutes の7字は寄せて書けるので true です。
func (e runeEncoder) encodable(r rune) bool {
	if _, ok := jisSubstitutes[r]; ok {
		return true
	}
	_, err := e.enc.String(string(r))
	return err == nil
}

// firstUnencodable は s のうち Value で書けない最初の文字を返します。すべて書けるときは nil を返します。
// s は正しいUTF-8であることを前提にします。
func firstUnencodable(s string) *UnencodableError {
	e := newRuneEncoder()
	for i, r := range s {
		if !e.encodable(r) {
			return &UnencodableError{Rune: r, Offset: i}
		}
	}
	return nil
}
