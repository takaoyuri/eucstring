# eucstring

Go package for handling EUC-JP database strings as UTF-8 strings.

## Installation

```sh
go get github.com/takaoyuri/eucstring
```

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
- EUC-JPに変換できない文字の置き換え（`ReplaceUnsupported`）

## EUC-JPの変換

EUC-JPとUTF-8の変換は、PHP 8.5のmbstringで`'EUC-JP'`を指定したときと同じ結果になります。
正しいバイト列も不正なバイト列も、PHP 8.5.14の`mb_convert_encoding`（既定の設定）と全件で同じ結果になることをテストで確かめています。

- 読み込み（EUC-JP→UTF-8）
  - JIS X 0208（2バイト）、半角カナ（`0x8E`）、JIS X 0212（`0x8F`の3バイト）を読みます。
  - `0xA1C1`は〜 U+301C WAVE DASH、`0xA1C2`は‖ U+2016、`0xA1DD`は− U+2212、`0xA1F1` `0xA1F2` `0xA2CC`は¢ £ ¬ になります。
  - NEC特殊文字（13区）とNEC選定IBM拡張文字（89〜92区）は読めません。
  - 読めないバイト列はエラーにせず、`?`に置き換えます。PHPと同じく、先頭バイトに続くバイトは、ASCIIでも一緒に`?`になります（例: `0xA4 0x41`は`?`）。
- 書き込み（UTF-8→EUC-JP）
  - 〜 U+301C と ～ U+FF5E はどちらも`0xA1C1`になります。‖と∥、−と－、¢と￠、£と￡、¬と￢も同じです。
  - ‾ U+203E OVERLINEは`0xA1B1`（読むと￣ U+FFE3）になります。
  - JIS X 0212の文字（À、丂など）は`0x8F`の3バイトで書きます。
  - NEC特殊文字とIBM拡張文字（① Ⅰ ㈱ 髙 﨑など）、¥ U+00A5、— U+2014、NO-BREAK SPACE、絵文字は書けません。`Value`は`ErrUnencodable`を返します。

対応表はUnicode, Inc.のJIS0208.TXTとJIS0212.TXTから`go generate`で生成しています（`internal/eucjp`）。

### golang.org/x/text/encoding/japanese からの変更点（破壊的変更）

以前の版は`golang.org/x/text/encoding/japanese`の`EUCJP`（WHATWG Encoding Standardの対応表）で変換していました。次の点で結果が変わります。

| 項目 | 以前 | 現在（PHP 8.5の`'EUC-JP'`） |
| --- | --- | --- |
| `0xA1C1` `0xA1C2` `0xA1DD` `0xA1F1` `0xA1F2` `0xA2CC`の読み込み | ～ ∥ － ￠ ￡ ￢（全角） | 〜 ‖ − ¢ £ ¬ |
| 13区・89〜92区の読み込み | ① 髙などとして読む | 読めない（`?`） |
| `0x8FA2B7`の読み込み | ～ U+FF5E | ~ U+007E |
| 不正なバイト列の読み込み | U+FFFD（先頭バイトだけを置き換える） | `?`（続くバイトも一緒に置き換える） |
| 〜 ‖ − ¢ £ ¬ ‾ の書き込み | `ErrUnencodable` | 書ける |
| ① Ⅰ ㈱ 髙 﨑などの書き込み（167文字） | 13区・89〜92区に書く | `ErrUnencodable` |
| JIS X 0212にもある漢字（279文字）と№の書き込み | 89〜92区、13区に書く | `0x8F`の3バイトで書く |
| `ErrUnencodable`のエラーメッセージ | `encoding: rune not supported by encoding.` | `U+2460 cannot be encoded in EUC-JP`（文字を含む） |

## Replacing unsupported characters

`EUCString`の`Value`は、EUC-JPに変換できない文字（①、髙、¥ U+00A5、絵文字など）があるとエラーを返します。
自由入力欄など、置き換えて保存してよい値は、DBへ書き込む前に`ReplaceUnsupported`で置き換えてください。

```go
replaced, unsupported := eucstring.ReplaceUnsupported(input)
if len(unsupported) > 0 {
	log.Printf("EUC-JPに変換できない文字を?に置き換えました: %q", unsupported)
}
form.Note = eucstring.EUCString(replaced)
```

`ReplaceUnsupported`は次の順で置き換えます。

1. EUC-JPに変換できない文字のうち、1文字で意味の同じ文字があるものを変換します。

   | 変換前 | 変換後 |
   | --- | --- |
   | — U+2014 EM DASH | ― U+2015 HORIZONTAL BAR |
   | ¥ U+00A5 YEN SIGN | ￥ U+FFE5 FULLWIDTH YEN SIGN |
   | U+00A0 NO-BREAK SPACE | 半角スペース U+0020 SPACE |
   | ￤ U+FFE4 FULLWIDTH BROKEN BAR | ¦ U+00A6 BROKEN BAR |
   | 〝 U+301D REVERSED DOUBLE PRIME QUOTATION MARK | “ U+201C LEFT DOUBLE QUOTATION MARK |
   | 〟 U+301F LOW DOUBLE PRIME QUOTATION MARK | ” U+201D RIGHT DOUBLE QUOTATION MARK |
   | ＂ U+FF02 FULLWIDTH QUOTATION MARK | " U+0022 QUOTATION MARK |
   | ＇ U+FF07 FULLWIDTH APOSTROPHE | ' U+0027 APOSTROPHE |

   〜 U+301C、− U+2212、‾ U+203E などはそのままEUC-JPに変換できるので、置き換えません。

2. それでもEUC-JPに変換できない文字（①、髙、絵文字など）と不正なUTF-8のバイトを`?`に置き換えます。

2つ目の戻り値は`?`に置き換えた文字です（出現順、重複なし）。置き換えがなければ`nil`です。
対応表による変換だけが起きたかどうかは、戻り値の文字列と元の文字列を比較して判定します。
`ReplaceUnsupported`は`SetMode`の設定に関係なく、EUC-JPを基準に置き換えます。

## Errors

値の内容によるエラーは、`errors.Is`で判定できます。

| エラー | 返す場面 |
| --- | --- |
| `ErrUnencodable` | `Value`（EUC-JPモード）: EUC-JPに変換できない文字がある |
| `ErrInvalidUTF8` | `Value`: 値が不正なUTF-8 / `Scan`・`ScanText`（UTF-8モード）: DBの値が不正なUTF-8 |

`Scan`に未対応の型を渡したときのエラーは、どちらにも当たりません（呼び出し側の不具合のため）。

```go
if errors.Is(err, eucstring.ErrUnencodable) {
	// 入力の誤りとして扱う
}
```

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

## License

MIT

`internal/eucjp/tables.go`はUnicode, Inc.のデータファイル（JIS0208.TXT、JIS0212.TXT）から生成しており、Unicode License V3に従います（`internal/eucjp/LICENSE-UNICODE`）。
