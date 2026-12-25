package eucjp

import (
	"bytes"
	"errors"
	"math/rand/v2"
	"testing"
	"unicode/utf8"
)

// refDecode は Decode の手順を 1 文字ずつ素朴に書いたものです。1 文字の結果は Decode から得ます
// （1 文字の結果は TestMatchesPHP が PHP と照合している）。
func refDecode(in []byte) string {
	var out []byte
	for i := 0; i < len(in); {
		size := 1
		switch c := in[i]; {
		case c == 0x8F:
			size = 3
		case c == 0x8E || c >= 0xA1 && c <= 0xFE:
			size = 2
		}
		end := min(i+size, len(in))
		if in[i] == 0x8F && end-i < 3 {
			end = len(in)
		}
		out = append(out, Decode(in[i:end])...)
		i = end
	}
	return string(out)
}

// refEncode は 1 文字ずつ Encode して連結します。不正な UTF-8 は utf8.RuneError として返します。
func refEncode(s string) ([]byte, error) {
	out := []byte{}
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			return nil, &UnencodableError{Rune: utf8.RuneError}
		}
		b, err := Encode(s[i : i+size])
		if err != nil {
			return nil, err
		}
		out = append(out, b...)
		i += size
	}
	return out, nil
}

// 乱数の入力で、Decode / Encode が 1 文字ずつ変換して連結した結果と同じことを確かめる。
// 長さは、スタックのバッファに収まるものと収まらないものの両方を含む。
func TestMatchesReference(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(1, 2))
	pick := func(set []byte) byte { return set[rng.IntN(len(set))] }
	// 先頭バイトと後続バイトの境界になる値を多めに出す。
	edge := []byte{0x00, 'A', 0x7E, 0x7F, 0x80, 0x8E, 0x8F, 0xA0, 0xA1, 0xA2, 0xB0, 0xDF, 0xE0, 0xFE, 0xFF}
	for n := 0; n < 200000; n++ {
		size := rng.IntN(40)
		if n%100 == 0 {
			size = rng.IntN(600)
		}
		in := make([]byte, size)
		for i := range in {
			switch rng.IntN(4) {
			case 0:
				in[i] = pick(edge)
			case 1:
				in[i] = byte(0x20 + rng.IntN(0x5F))
			default:
				in[i] = byte(0xA1 + rng.IntN(0x5E))
			}
		}
		want := refDecode(in)
		if got := Decode(in); got != want {
			t.Fatalf("Decode(% X) = %q, want %q", in, got, want)
		}
		if got := Decode(string(in)); got != want {
			t.Fatalf("Decode(string(% X)) = %q, want %q", in, got, want)
		}
	}

	runes := []rune{0, 'a', '~', 0x7F, 0x80, 0xA2, 0xA5, 0xE9, 0x7FF, 0x800, 0x2016, 0x2225, 0x3042, 0x4E02, 0x4E9C,
		0xD7FF, 0xE000, 0xFF5E, 0xFF61, 0xFF9F, 0xFFA0, 0xFFE2, 0xFFFD, 0xFFFF, 0x10000, 0x1F600, 0x10FFFF, '①', '髙'}
	bad := []string{"\xff", "\x80", "\xC0\x80", "\xE0\x80\x80", "\xE3\x81", "\xED\xA0\x80", "\xF0\x9F\x98", "\xF4\x90\x80\x80", "\xC2"}
	for n := 0; n < 300000; n++ {
		var b []byte
		size := rng.IntN(12)
		if n%100 == 0 {
			size = rng.IntN(300)
		}
		for i := 0; i < size; i++ {
			switch k := rng.IntN(40); {
			case k == 0:
				b = append(b, bad[rng.IntN(len(bad))]...)
			case k < 4:
				b = append(b, string(runes[rng.IntN(len(runes))])...)
			case k < 12:
				b = append(b, byte(0x20+rng.IntN(0x5F)))
			case k < 16:
				b = append(b, string(rune(0x80+rng.IntN(0x780)))...)
			case k < 18:
				b = append(b, string(rune(0xFF00+rng.IntN(0xF0)))...)
			default:
				b = append(b, string(rune(0x3000+rng.IntN(0x7000)))...)
			}
		}
		want, wantErr := refEncode(string(b))
		got, gotErr := Encode(string(b))
		if wantErr != nil {
			var w, g *UnencodableError
			if !errors.As(wantErr, &w) || !errors.As(gotErr, &g) || w.Rune != g.Rune {
				t.Fatalf("Encode(%q): err = %v, want %v", b, gotErr, wantErr)
			}
			if got != nil {
				t.Fatalf("Encode(%q): エラーのときは nil を返す", b)
			}
			continue
		}
		if gotErr != nil || !bytes.Equal(got, want) {
			t.Fatalf("Encode(%q) = % X, %v, want % X", b, got, gotErr, want)
		}
	}
}

func TestEncodeEmptyIsNotNil(t *testing.T) {
	t.Parallel()
	got, err := Encode("")
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("Encode(\"\") = %#v, %v, want 空で nil でないスライス", got, err)
	}
}

// 割り当ての回数。Decode は、出力の上限がスタックのバッファに収まれば結果の文字列の 1 回、
// 収まらなければ作業用のバッファを足して 2 回。Encode は結果のスライスの 1 回。
func TestAllocs(t *testing.T) {
	short := []byte{0xC5, 0xEC, 0xB5, 0xFE, 'A', 0x8E, 0xB1}
	long := bytes.Repeat(short, 100)
	if n := testing.AllocsPerRun(100, func() { _ = Decode(short) }); n != 1 {
		t.Errorf("Decode（短い入力）: %v allocs, want 1", n)
	}
	if n := testing.AllocsPerRun(100, func() { _ = Decode(long) }); n != 2 {
		t.Errorf("Decode（長い入力）: %v allocs, want 2", n)
	}
	if n := testing.AllocsPerRun(100, func() { _ = Decode("ABC") }); n != 0 {
		t.Errorf("Decode（ASCII だけの string）: %v allocs, want 0", n)
	}
	if n := testing.AllocsPerRun(100, func() { _, _ = Encode("東京ABCｱ") }); n != 1 {
		t.Errorf("Encode: %v allocs, want 1", n)
	}
}
