package eucstring

import (
	"fmt"
	"unicode/utf8"

	"github.com/takaoyuri/eucstring/internal/eucjp"
)

// UnencodableError は、EUC-JP に変換できない文字のうち最初のものを表します（Value、EUC-JPモード）。
// Value が返すエラーから errors.As で取り出せます。そのエラーは errors.Is(err, ErrUnencodable) も満たします。
type UnencodableError struct {
	// Rune は変換できない最初の文字です。
	Rune rune
	// Offset は、その文字が始まる位置の、値の先頭からのバイト数です。
	Offset int
}

func (e *UnencodableError) Error() string {
	return fmt.Sprintf("U+%04X cannot be encoded in EUC-JP", e.Rune)
}

// Unencodable は、s のうち EUC-JP に変換できない文字を、重複を除いて出現順に返します。
// すべて変換できるときは nil を返します。判定は Value（EUC-JPモード）と同じ表で、SetMode の設定には関係しません。
//
// 不正な UTF-8 のバイトは文字ではないので、結果に含めず読み飛ばします
// （Value はこれを ErrInvalidUTF8 にします。調べるには utf8.ValidString を使ってください）。
// 正しく符号化された U+FFFD は変換できない文字として含めます。
func Unencodable(s string) []rune {
	var found []rune
	// seen は found に入れた文字の集合。変換できない文字が見つかったときだけ作る。
	var seen map[rune]struct{}
	for i := 0; i < len(s); {
		if s[i] < utf8.RuneSelf {
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if size == 1 || eucjp.Encodable(r) {
			// size == 1 は不正な UTF-8 のバイト（r は utf8.RuneError）。
			continue
		}
		if _, ok := seen[r]; ok {
			continue
		}
		if seen == nil {
			seen = make(map[rune]struct{})
		}
		seen[r] = struct{}{}
		found = append(found, r)
	}
	return found
}
