# eucstring

Go package for handling EUC-JP database strings as UTF-8 strings.

## Installation

```sh
go get github.com/takaoyuri/eucstring@latest
```

読み書きには WHATWG の EUC-JP の対応表（`golang.org/x/text/encoding/japanese`）を使います。

## Usage

```go
import "github.com/takaoyuri/eucstring"

type Book struct {
	Title eucstring.EUCString
}
```

## Features

- `database/sql.Scanner`
- `database/sql/driver.Valuer`
- JSON marshal/unmarshal
- EUC-JPに変換できない文字の検出（`Unencodable`）と置き換え（`ReplaceUnsupported`）

## Writing characters that differ between JIS and WHATWG

`EUCString`の`Value`は、WHATWG の対応表では変換できない次の9字を、右側の WHATWG の値と同じ EUC-JP のバイトで書きます。
DB から読むと、右側の WHATWG の値になります。

- 〜 − ‖ ¢ £ ¬ の6字は、JIS X 0208 の対応表（Unicode の JIS0208.TXT）と WHATWG の対応表とで、同じバイトに対応する Unicode の値が違う字です。
- ‾ OVERLINE と ¥ YEN SIGN は JIS X 0201 のラテン文字の`0x7E`と`0x5C`にあたる字です。EUC-JP の`0x7E`と`0x5C`は ASCII の`~`と`\`として扱うので、全角の ￣ と ￥ と同じバイトで書きます。
- — EM DASH は、Unicode の JIS0208.TXT と WHATWG の対応表がどちらも`0xA1BD`（ダッシュ）を ― U+2015 に対応させているので、そのバイトで書きます。

| 書ける字 | WHATWG の値（読み取りの結果） | EUC-JP |
| --- | --- | --- |
| 〜 U+301C WAVE DASH | ～ U+FF5E FULLWIDTH TILDE | `0xA1C1` |
| − U+2212 MINUS SIGN | － U+FF0D FULLWIDTH HYPHEN-MINUS | `0xA1DD` |
| ‖ U+2016 DOUBLE VERTICAL LINE | ∥ U+2225 PARALLEL TO | `0xA1C2` |
| ¢ U+00A2 CENT SIGN | ￠ U+FFE0 FULLWIDTH CENT SIGN | `0xA1F1` |
| £ U+00A3 POUND SIGN | ￡ U+FFE1 FULLWIDTH POUND SIGN | `0xA1F2` |
| ¬ U+00AC NOT SIGN | ￢ U+FFE2 FULLWIDTH NOT SIGN | `0xA2CC` |
| ‾ U+203E OVERLINE | ￣ U+FFE3 FULLWIDTH MACRON | `0xA1B1` |
| ¥ U+00A5 YEN SIGN | ￥ U+FFE5 FULLWIDTH YEN SIGN | `0xA1EF` |
| — U+2014 EM DASH | ― U+2015 HORIZONTAL BAR | `0xA1BD` |

保存する値と検索の鍵のどちらにも`EUCString`を使えば、`a〜b`と`a～b`は同じバイトになり、同じ行に一致します。
`Value`は Go の文字列を書き換えないので、保存した値と読み直した値を Go の中で比べるときは、
比べる前に`ReplaceUnsupported`で WHATWG の値にそろえてください。

## Finding unencodable characters

`Unencodable`は、文字列のうち`Value`（EUC-JPモード）で書けない文字を返します。
フォームで「この字は使えません」と知らせるときなどに使います。

```go
if chars := eucstring.Unencodable(form.Name); len(chars) > 0 {
	return fmt.Errorf("名前に使えない文字があります: %s", string(chars))
}
```

- 書けない文字を、出現順に返します。同じ文字は最初の1回だけ返します（重複を除きます）。
- すべて書けるときは`nil`を返します。上の9字は`Value`で書けるので含めません。
- 不正なUTF-8のバイトは U+FFFD（`utf8.RuneError`）として含めます。区別するときは`utf8.ValidString`を使ってください。
- EUC-JPモードでは、`Unencodable`が`nil`を返すことと、`Value`が成功することは一致します。
- `SetMode`の設定に関係なく、EUC-JPを基準に判定します。

## Replacing unsupported characters

`EUCString`の`Value`は、上の9字を除き、EUC-JPに変換できない文字（絵文字など）があるとエラーを返します。
自由入力欄など、置き換えて保存してよい値は、DBへ書き込む前に`ReplaceUnsupported`で置き換えてください。

```go
replaced, unsupported := eucstring.ReplaceUnsupported(input)
if len(unsupported) > 0 {
	log.Printf("EUC-JPに変換できない文字を?に置き換えました: %q", unsupported)
}
form.Note = eucstring.EUCString(replaced)
```

`ReplaceUnsupported`は次の順で置き換えます。

1. EUC-JPに変換できない文字のうち、対応する文字があるものを変換します。
   上の9字（〜 U+301C → ～ U+FF5E など）に加えて、次の1字を変換します。

   | 変換前 | 変換後 |
   | --- | --- |
   | U+00A0 NO-BREAK SPACE | 半角スペース U+0020 SPACE |

   NO-BREAK SPACE は元の字とは別の字になるため、`Value`では変換せずにエラーを返します。

2. それでもEUC-JPに変換できない文字と不正なUTF-8のバイトを`?`に置き換えます。

2つ目の戻り値は`?`に置き換えた文字です（出現順、重複なし）。置き換えがなければ`nil`です。
対応表による変換だけが起きたかどうかは、戻り値の文字列と元の文字列を比較して判定します。
`ReplaceUnsupported`は`SetMode`の設定に関係なく、EUC-JPを基準に置き換えます。

## Errors

値の内容によるエラーは、`errors.Is`で判定できます。

| エラー | 返す場面 |
| --- | --- |
| `ErrUnencodable` | `Value`（EUC-JPモード）: EUC-JPに変換できない文字がある（上の9字は変換できる） |
| `ErrInvalidUTF8` | `Value`: 値が不正なUTF-8 / `Scan`・`ScanText`（UTF-8モード）: DBの値が不正なUTF-8 |

`Scan`に未対応の型を渡したときのエラーは、どちらにも当たりません（呼び出し側の不具合のため）。

```go
if errors.Is(err, eucstring.ErrUnencodable) {
	// 入力の誤りとして扱う
}
```

`ErrUnencodable`のエラーからは、変換できない最初の文字と、その位置（値の先頭からのバイト数）を`errors.As`で取り出せます。

```go
var ue *eucstring.UnencodableError
if errors.As(err, &ue) {
	fmt.Printf("%q at byte %d\n", ue.Rune, ue.Offset) // '①' at byte 12
}
```

エラーのメッセージにも文字と位置が入ります（例: `EUCString: failed to convert UTF-8 to EUC-JP: U+2460 '①' at byte 12 cannot be encoded in EUC-JP`）。

EUC-JPモードの`Scan`・`ScanText`は、DBの値にEUC-JPとして不正なバイト列（`0xFF`、字の割り当てがない区点など）があってもエラーにせず、その部分を U+FFFD にして読みます。
U+FFFD はEUC-JPに変換できないので、読んだ値をそのまま`Value`で書き戻すと`ErrUnencodable`になります（`UnencodableError`の`Rune`は U+FFFD）。
書き戻すときは、`ReplaceUnsupported`で`?`に置き換えてください。

## Database encoding migration

`EUCString`は既存環境との互換性のため、既定ではDB値をEUC-JPとして扱います。
UTF-8のDBへ移行する場合は、アプリケーション起動時に設定を変更して変換をスキップできます。

アプリケーションの起動処理で、DB接続を利用する前に`SetMode`を一度だけ呼び出してください。

```go
if err := eucstring.SetMode(eucstring.ModeUTF8); err != nil {
	log.Fatal(err)
}
```

`euc-jp`モードでは読み取り時にEUC-JPからUTF-8へ、書き込み時にUTF-8からEUC-JPへ変換します。
`utf-8`モードでは読み書きとも変換しません。1プロセスが1種類のDBエンコーディングだけを扱う前提です。
EUC-JPとUTF-8のDBを同一プロセスで併用する場合は、このプロセス全体の設定方式ではなく接続単位の型・設定を使用してください。

モード切り替え前に、接続セッションとドライバがアプリケーションの想定するエンコーディングで動作していることを確認してください。
sqlcのoverrideはこれらの値を取得しないため、DB接続後に次のSQLを実行して確認します。

```sql
SHOW server_encoding;
SHOW client_encoding;
```

あわせて、使用するドライバが接続時に返す文字列の形式と、アプリケーションが接続しているDBが想定どおりであることを確認してください。
アプリケーションが受け取る文字列がUTF-8になるよう、接続セッションの`client_encoding`とドライバの返却形式を確認してから、`ModeUTF8`へ切り替えます。

これは移行期間の暫定機能です。移行完了後はsqlcのoverrideを通常の`string`（または変換しないUTF-8専用型）へ変更し、
旧DB向けの`EUCString`を新規用途で使わないことを推奨します。

## Development

[Nix](https://nixos.org/)（flakes を有効にしたもの）があれば、`nix develop`でテストに要るツールをそろえられます。
シェルには Go 1.26、`-race`に使う C コンパイラ（Linux では gcc、macOS では clang）、PostgreSQL 18 が入り、`CGO_ENABLED=1`が設定されます。

```sh
nix develop -c go vet ./...
nix develop -c gofmt -l .
nix develop -c go test -count=1 ./...
nix develop -c go test -race ./...
```

`nix develop`だけを実行すると、これらのツールが使えるシェルに入ります。

### PostgreSQL の統合テスト

`integration/`には、実際の PostgreSQL に読み書きして確かめるテストがあります。
pgx への依存をライブラリに足さないよう、別のモジュールにしています。上の`go test ./...`には含まれません。

次のスクリプトは、一時ディレクトリに PostgreSQL を起動し、EUC_JP のデータベースを作って統合テストを実行します。
サーバーは一時ディレクトリの Unix ソケットだけで待ち受け、終わると止めて一時ディレクトリを消します。
引数は`go test`にそのまま渡します。

```sh
nix develop -c scripts/integration-test.sh
nix develop -c scripts/integration-test.sh -race -v
```

テストは、client_encoding を EUC_JP にして、text と bytea の列それぞれで、pgx のネイティブの接続と`database/sql`の両方を確かめます。
確かめる内容は、9字と WHATWG の側の字の保存バイト・読み取り・`WHERE`での一致、書けない字の`UnencodableError`、普通の日本語の往復です。

用意済みのサーバーで実行するときは、エンコーディングが EUC_JP のデータベースへの接続文字列を`EUCSTRING_PG_DSN`に入れます。
テストは接続ごとの一時テーブルだけを使います。`EUCSTRING_PG_DSN`がないときは、テストを飛ばします。

```sh
createdb -E EUC_JP -l C -T template0 eucstring_test
cd integration
EUCSTRING_PG_DSN='host=localhost dbname=eucstring_test sslmode=disable' go test -count=1 ./...
```

## License

MIT
