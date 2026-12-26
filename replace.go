package eucstring

import (
	"strings"

	"golang.org/x/text/encoding/japanese"
)

// jisSubstitutes は、JIS系の変換や日本語の入力で使われるがx/text（WHATWG）では変換できない9字を、
// 同じEUC-JPの字にあたるWHATWG側の値へ寄せる対応表です。Value と ReplaceUnsupported の両方で使います。
//
// 〜 − ‖ ¢ £ ¬ の6字は、JIS X 0208 の対応表（JIS0208.TXT）とWHATWGの対応表とで、
// 同じEUC-JPのバイト（〜 なら 0xA1C1）に対応する Unicode の値が違う字です。
// ‾ OVERLINE と ¥ YEN SIGN は JIS X 0201 のラテン文字の 0x7E と 0x5C にあたる字で、
// EUC-JPの1バイト目の範囲はASCIIとして扱うため、全角の ￣ FULLWIDTH MACRON（0xA1B1）と ￥ FULLWIDTH YEN SIGN（0xA1EF）と同じバイトで書きます。
// — EM DASH は、JIS0208.TXT とWHATWGの対応表がどちらも U+2015 に対応させている 0xA1BD（ダッシュ）で書きます。
var jisSubstitutes = map[rune]rune{
	0x301C: 0xFF5E, // 〜 WAVE DASH → ～ FULLWIDTH TILDE（0xA1C1）
	0x2212: 0xFF0D, // − MINUS SIGN → － FULLWIDTH HYPHEN-MINUS（0xA1DD）
	0x2016: 0x2225, // ‖ DOUBLE VERTICAL LINE → ∥ PARALLEL TO（0xA1C2）
	0x00A2: 0xFFE0, // ¢ CENT SIGN → ￠ FULLWIDTH CENT SIGN（0xA1F1）
	0x00A3: 0xFFE1, // £ POUND SIGN → ￡ FULLWIDTH POUND SIGN（0xA1F2）
	0x00AC: 0xFFE2, // ¬ NOT SIGN → ￢ FULLWIDTH NOT SIGN（0xA2CC）
	0x203E: 0xFFE3, // ‾ OVERLINE → ￣ FULLWIDTH MACRON（0xA1B1）
	0x00A5: 0xFFE5, // ¥ YEN SIGN → ￥ FULLWIDTH YEN SIGN（0xA1EF）
	0x2014: 0x2015, // — EM DASH → ― HORIZONTAL BAR（0xA1BD）
}

// extraSubstitutes は、EUC-JPに対応する字がないが、意味の近い字に寄せて書ける文字の対応表です。
// 元の字とは別の字になるため、Value では寄せず、ReplaceUnsupported だけで使います。
var extraSubstitutes = map[rune]rune{
	0x00A0: 0x0020, // NO-BREAK SPACE → SPACE
}

// substitute は ReplaceUnsupported で使う対応表で r を引きます。
func substitute(r rune) (rune, bool) {
	if s, ok := jisSubstitutes[r]; ok {
		return s, true
	}
	s, ok := extraSubstitutes[r]
	return s, ok
}

// unsupportedReplacement はEUC-JPに変換できない文字の置換文字です。
const unsupportedReplacement = '?'

// ReplaceUnsupported は文字列をEUC-JPに必ず変換できる形へ置き換えて返します。
//
// まず、EUC-JPに変換できない文字のうち対応する文字があるもの（〜 U+301C → ～ U+FF5E、— U+2014 → ― U+2015 など）を変換します。
// それでもEUC-JPに変換できない文字（絵文字など）と不正なUTF-8のバイトは '?' に置き換えます。
// NO-BREAK SPACE U+00A0 は、Value ではエラーになりますが、この関数では半角スペースに寄せます。
//
// 2つ目の戻り値は '?' に置き換えた文字です。出現順に、重複を除いて返します。
// 不正なUTF-8のバイトは utf8.RuneError として返します。'?' への置き換えがなければnilです。
// 対応表による変換だけが起きたかどうかは、戻り値の文字列と引数を比較して判定してください。
//
// EUCString の Value は、〜 U+301C、− U+2212、‖ U+2016、¢ U+00A2、£ U+00A3、¬ U+00AC、‾ U+203E、¥ U+00A5、— U+2014 の9字を
// この関数と同じバイトで書き、それ以外の変換できない文字があるとエラーを返します。
// 置き換えてよい入力に限り、DBへ書き込む前にこの関数を呼び出してください。
// 戻り値の文字列では9字もWHATWG側の値（～ U+FF5E など）になるため、DBから読んだ値と比べられます。
// この関数はSetModeで設定したモードに関係なく、EUC-JPを基準に置き換えます。
func ReplaceUnsupported(s string) (string, []rune) {
	// 対応表の変換元はいずれも x/text で変換できないため、全体を変換できれば置き換えは不要です。
	// Value が使う encodeEUCJP は9字を寄せて成功するため、ここでは寄せない utf8ToEUCJP で判定します。
	if _, err := utf8ToEUCJP(s); err == nil {
		return s, nil
	}

	encoder := japanese.EUCJP.NewEncoder()
	var b strings.Builder
	b.Grow(len(s))
	var unsupported []rune
	// seen は '?' に置き換えた文字の重複判定に使います。変換できない文字が見つかるまで作りません。
	var seen map[rune]struct{}
	for _, r := range s {
		if sub, ok := substitute(r); ok {
			r = sub
		}
		if _, err := encoder.String(string(r)); err != nil {
			if _, ok := seen[r]; !ok {
				if seen == nil {
					seen = make(map[rune]struct{})
				}
				seen[r] = struct{}{}
				unsupported = append(unsupported, r)
			}
			r = unsupportedReplacement
		}
		b.WriteRune(r)
	}
	return b.String(), unsupported
}
