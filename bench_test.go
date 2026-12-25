package eucstring

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/takaoyuri/eucstring/internal/eucjp"
)

// benchTexts はベンチマークの入力（UTF-8）。名前の数字はおおよそのバイト数。
// ASCII だけ、日本語だけ、半角カナ、混在、JIS X 0212（3 バイトになる文字）を、短いものと長いもので用意する。
//
// 版の間で比べるときの例:
//
//	go test -run '^$' -bench . -count 10 -benchtime 0.2s . > new.txt
//	benchstat old.txt new.txt
var benchTexts = map[string]string{
	"ascii8":   "ABC-1234",
	"ascii30":  "The quick brown fox jumps over",
	"ascii3k":  strings.Repeat("The quick brown fox jumps over the lazy dog. ", 66),
	"ja8":      "東京都港区",
	"ja30":     "東京都千代田区丸の内一丁目九番一号グラントウキョウ",
	"ja3k":     strings.Repeat("吾輩は猫である。名前はまだ無い。どこで生れたかとんと見当がつかぬ。", 30),
	"kana30":   "ｶﾌﾞｼｷｶﾞｲｼｬ ﾃｽﾄｼｮｳｼﾞ",
	"mixed60":  "商品コード ABC-1234 ｶﾀｶﾅ 株式会社テスト 2026年12月25日 納品",
	"mixed3k":  strings.Repeat("id=12345,name=山田太郎,addr=Tokyo Chiyoda-ku 1-9-1,memo=ｶﾀｶﾅ OK\n", 50),
	"x0212_30": "Café déjà vu 丂丄丅丌丒 naïve",
}

// benchAll はすべての入力、benchFew は Scan のように入力の種類で差が出にくい項目に使う一部。
var benchAll = []string{"ascii8", "ascii30", "ascii3k", "ja8", "ja30", "ja3k", "kana30", "mixed60", "mixed3k", "x0212_30"}
var benchFew = []string{"ascii30", "ja8", "ja30", "ja3k", "mixed60"}

func mustEUC(b *testing.B, name string) []byte {
	b.Helper()
	euc, err := eucjp.Encode(benchTexts[name])
	if err != nil {
		b.Fatal(err)
	}
	return euc
}

func BenchmarkDecode(b *testing.B) {
	for _, name := range benchAll {
		euc := mustEUC(b, name)
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = eucjp.Decode(euc)
			}
		})
	}
}

func BenchmarkEncode(b *testing.B) {
	for _, name := range benchAll {
		s := benchTexts[name]
		mustEUC(b, name)
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := eucjp.Encode(s); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkScanBytes(b *testing.B) {
	for _, name := range benchFew {
		euc := mustEUC(b, name)
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			var e EUCString
			for b.Loop() {
				if err := e.Scan(euc); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkScanString(b *testing.B) {
	for _, name := range []string{"ja30", "mixed60"} {
		var src any = string(mustEUC(b, name))
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			var e EUCString
			for b.Loop() {
				if err := e.Scan(src); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkScanText(b *testing.B) {
	for _, name := range []string{"ja30", "mixed60"} {
		src := pgtype.Text{String: string(mustEUC(b, name)), Valid: true}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			var e EUCString
			for b.Loop() {
				if err := e.ScanText(src); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkValue(b *testing.B) {
	for _, name := range benchAll {
		e := EUCString(benchTexts[name])
		mustEUC(b, name)
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := e.Value(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkScanParallel(b *testing.B) {
	for _, name := range []string{"mixed60", "ja3k"} {
		euc := mustEUC(b, name)
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			b.RunParallel(func(pb *testing.PB) {
				var e EUCString
				for pb.Next() {
					if err := e.Scan(euc); err != nil {
						b.Error(err)
						return
					}
				}
			})
		})
	}
}

func BenchmarkValueParallel(b *testing.B) {
	for _, name := range []string{"mixed60", "ja3k"} {
		e := EUCString(benchTexts[name])
		mustEUC(b, name)
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					if _, err := e.Value(); err != nil {
						b.Error(err)
						return
					}
				}
			})
		})
	}
}
