package eucjp

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/text/transform"
)

// PHP 8.5.14 の mbstring 'EUC-JP' の全件の変換結果（testdata/php/dump.php の出力）の SHA-256 です。
// 出力は 12 MB あるので、リポジトリにはハッシュだけを置きます。
// 取得に使ったイメージ: php:8.5-cli（php@sha256:50449b46baf90d8009a86cfd34d166d89c9a1b04cb44450f9e736dd9bde541bb、PHP 8.5.14）。
const (
	phpDecodeSHA256 = "39a879f4a4ffa14dbdb4db869b4e6f3bf648f87b6adae9ece5bfbcfa4a94f694"
	phpEncodeSHA256 = "c5721cc02f08dbfd179d4c49602bc9a8e4541f5b98b3690e6d4fe7a411757c6e"
)

// decodeInputs は dump.php の decode.tsv と同じ順に入力のバイト列を返します。
func decodeInputs() [][]byte {
	inputs := make([][]byte, 0, 262400)
	for a := 0; a < 256; a++ {
		inputs = append(inputs, []byte{byte(a)})
		for b := 0; b < 256; b++ {
			inputs = append(inputs,
				[]byte{byte(a), byte(b)},
				[]byte{byte(a), byte(b), 'A'},
				[]byte{0x8F, byte(a), byte(b)},
				[]byte{0x8F, byte(a), byte(b), 'A'},
			)
		}
	}
	return inputs
}

func dumpDecode() []byte {
	var buf bytes.Buffer
	for _, in := range decodeInputs() {
		out, _, err := transform.Bytes(NewDecoder(), in)
		if err != nil {
			panic(err)
		}
		fmt.Fprintf(&buf, "%x\t%x\n", in, out)
	}
	return buf.Bytes()
}

func dumpEncode() []byte {
	var buf bytes.Buffer
	for r := rune(0); r <= 0x10FFFF; r++ {
		if r >= 0xD800 && r <= 0xDFFF {
			continue
		}
		out, _, err := transform.String(NewEncoder(), string(r))
		if err != nil {
			fmt.Fprintf(&buf, "%X\t-\n", r)
		} else {
			fmt.Fprintf(&buf, "%X\t%x\n", r, out)
		}
	}
	return buf.Bytes()
}

// 全件の変換結果が PHP 8.5.14 と同じことを、出力の SHA-256 で確かめる。
// 一致しないときは、出力をファイルに書き出す。dump.php の出力と diff で比べられる。
func TestMatchesPHP(t *testing.T) {
	if testing.Short() {
		t.Skip("全件の比較は数秒かかる")
	}
	for _, tc := range []struct {
		name string
		dump func() []byte
		want string
	}{
		{"decode.tsv", dumpDecode, phpDecodeSHA256},
		{"encode.tsv", dumpEncode, phpEncodeSHA256},
	} {
		got := tc.dump()
		sum := sha256.Sum256(got)
		if hex.EncodeToString(sum[:]) == tc.want {
			continue
		}
		dir, err := os.MkdirTemp("", "eucjp-php")
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, tc.name)
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Errorf("%s: PHP 8.5.14 の結果と一致しません。出力: %s", tc.name, path)
	}
}
