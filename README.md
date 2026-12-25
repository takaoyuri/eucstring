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

## EUC-JPの変換

### 対応表

文字の対応は、Unicode, Inc.の対応表JIS0208.TXT（JIS X 0208）とJIS0212.TXT（JIS X 0212）に基づきます。
表は`go generate`で`internal/eucjp/tables.go`に生成しています。

| バイト列 | 文字 |
| --- | --- |
| `0x00`〜`0x7F` | ASCII（U+0000〜U+007F） |
| `0x8E` `0xA1`〜`0xDF` | 半角カナ（U+FF61〜U+FF9F） |
| `0xA1`〜`0xFE`の2バイト | JIS X 0208（JIS0208.TXTの対応） |
| `0x8F`と`0xA1`〜`0xFE`の2バイト | JIS X 0212（JIS0212.TXTの対応） |

この2つの表と違うのは次の8点です。

| 種類 | 文字 | バイト列 |
| --- | --- | --- |
| 読み書きとも | ＼ U+FF3C FULLWIDTH REVERSE SOLIDUS（JIS0208.TXTではU+005C） | `0xA1C0` |
| 書き込みだけ | ‾ U+203E OVERLINE | `0xA1B1`（読むと￣ U+FFE3） |
| 書き込みだけ | ∥ U+2225 PARALLEL TO | `0xA1C2`（読むと‖ U+2016） |
| 書き込みだけ | － U+FF0D FULLWIDTH HYPHEN-MINUS | `0xA1DD`（読むと− U+2212） |
| 書き込みだけ | ～ U+FF5E FULLWIDTH TILDE | `0xA1C1`（読むと〜 U+301C） |
| 書き込みだけ | ￠ U+FFE0 FULLWIDTH CENT SIGN | `0xA1F1`（読むと¢ U+00A2） |
| 書き込みだけ | ￡ U+FFE1 FULLWIDTH POUND SIGN | `0xA1F2`（読むと£ U+00A3） |
| 書き込みだけ | ￢ U+FFE2 FULLWIDTH NOT SIGN | `0xA2CC`（読むと¬ U+00AC） |

~ U+007Eは`0x7E`と`0x8FA2B7`（JIS X 0212）の両方から読み、`0x7E`で書きます。

### 読めないバイト列

- 対応表にない区点は読めません。NEC特殊文字（13区）とNEC選定IBM拡張文字（89〜92区）も対応表にないので読めません。
- 読めないバイト列はエラーにせず、`?`に置き換えます。区切りは次のとおりです。
  - 先頭バイトが`0xA1`〜`0xFE`か`0x8E`なら、続く1バイトと合わせて`?` 1つにします。続くバイトがASCIIでも一緒に置き換えます（例: `0xA4 0x41 0x42`は`?B`）。
  - 先頭バイトが`0x8F`なら、続く2バイトと合わせて`?` 1つにします。続くバイトが2つないまま終わるときは、残りをまとめて`?` 1つにします。
  - それ以外の`0x80`〜`0xFF`（`0x80`〜`0x8D`、`0x90`〜`0xA0`、`0xFF`）と、末尾で途切れた先頭バイトは、1バイトを`?` 1つにします。

### 書けない文字

対応表にない文字は書けません。`Value`は`ErrUnencodable`を返します。
NEC特殊文字とIBM拡張文字（① Ⅰ ㈱ 髙 﨑など）、¥ U+00A5、— U+2014、NO-BREAK SPACE、絵文字などが該当します。
書けない文字を別の文字に置き換える機能はありません。置き換えが必要なら、`Value`を呼ぶ前に呼び出し側で置き換えてください。

書く前に調べるには`Unencodable`を使います。書けない文字を、重複を除いて出現順に返します（なければ`nil`）。
判定は`Value`と同じ表で行い、`SetMode`の設定には関係しません。不正なUTF-8のバイトは文字ではないので結果に含めません（`utf8.ValidString`で調べてください）。

```go
if bad := eucstring.Unencodable(name); bad != nil {
	// name が "髙橋①様" なら bad は ['髙' '①']
	return fmt.Errorf("EUC-JPで書けない文字があります: %q", bad)
}
```

`Value`が返したエラーからは、`errors.As`で`*eucstring.UnencodableError`を取り出せます。
`Rune`は書けない最初の文字、`Offset`はその文字が始まる位置（値の先頭からのバイト数）です。

```go
_, err := eucstring.EUCString("株式会社①").Value()
var ue *eucstring.UnencodableError
if errors.As(err, &ue) {
	fmt.Printf("%q at byte %d\n", ue.Rune, ue.Offset) // '①' at byte 12
}
```

### v0.3.0 からの変更点（破壊的変更）

#### 変換の対応

v0.3.0までは`golang.org/x/text/encoding/japanese`の`EUCJP`（WHATWG Encoding Standardの対応表）で変換していました。次の点で結果が変わります。

| 項目 | 以前 | 現在 |
| --- | --- | --- |
| `0xA1C1` `0xA1C2` `0xA1DD` `0xA1F1` `0xA1F2` `0xA2CC`の読み込み | ～ ∥ － ￠ ￡ ￢（全角） | 〜 ‖ − ¢ £ ¬ |
| 13区・89〜92区の読み込み | ① 髙などとして読む | 読めない（`?`） |
| `0x8FA2B7`の読み込み | ～ U+FF5E | ~ U+007E |
| 不正なバイト列の読み込み | U+FFFD。続くバイトが範囲内で区点に文字がないだけなら（例: `0xA2 0xAF`、`0x8F 0xA1 0xA1`）列全体を1つにする。続くバイトが範囲外なら（例: `0xA4 0x41`）その手前までを1つにして、範囲外のバイトから読み直す | `?`。続くバイトが範囲外でも、先頭バイトで決まるバイト数をまとめて1つにする（例: `0xA4 0x41`は`?`） |
| 〜 ‖ − ¢ £ ¬ ‾ の書き込み | `ErrUnencodable` | 書ける |
| ① Ⅰ ㈱ 髙 﨑などの書き込み（167文字） | 13区・89〜92区に書く | `ErrUnencodable` |
| JIS X 0212にもある漢字（279文字）と№の書き込み | 89〜92区、13区に書く | `0x8F`の3バイトで書く |
| `ErrUnencodable`のエラーメッセージ | `encoding: rune not supported by encoding.` | `U+2460 cannot be encoded in EUC-JP`（文字を含む） |

#### 移行前の確認: 13区・89〜92区に書いた値

v0.3.0までは、NEC特殊文字とIBM拡張文字（① Ⅰ ㈱ 髙 﨑など447文字）を13区と89〜92区（先頭バイト`0xAD`、`0xF9`〜`0xFC`）に書いていました。
現在の版はこれらを読めないので、既存の値を読むとその文字が`?`になります。
**読んだ値をそのまま更新すると、DBの値が`?`で上書きされ、元の文字が失われます。**
更新する処理を新しい版で動かす前に、該当する値がないかDBを調べてください。

該当するのは、EUC-JPのバイト列を先頭から1文字ずつ区切ったとき、次の2バイトの文字を1つでも含む値です。

- 1バイト目が`0xAD`か`0xF9`〜`0xFC`
- 2バイト目が`0xA1`〜`0xFE`

文字の区切りは次のとおりです（読み込みと同じ区切りです）。

| 先頭バイト | 文字のバイト数 |
| --- | --- |
| `0x00`〜`0x7F` | 1 |
| `0x8E` | 2 |
| `0x8F` | 3 |
| `0xA1`〜`0xFE` | 2 |
| `0x80`〜`0x8D`、`0x90`〜`0xA0`、`0xFF` | 1 |

区切りを考えずに「`0xAD`を含む」のように探すと、文字の2バイト目や3バイト目に一致して誤検出します。
たとえば「きア」は`A4 AD A5 A2`で、2バイト目からの`AD A5`は13区の文字に見えますが、実際は「き」の2バイト目と「ア」の1バイト目です。
JIS X 0212の3バイトの文字（`0x8F`で始まる）も、2・3バイト目に`0xAD`や`0xF9`〜`0xFC`が来ることがあります。

MySQL（8.0以降、列の文字コードが`ujis`や`eucjpms`）の例です。
`HEX()`で値を16進の文字列にし、先頭から1文字ずつ読み進める正規表現で判定します。

```sql
SELECT id, HEX(name)
FROM customers
WHERE REGEXP_LIKE(
  HEX(name),
  '^([0-7][0-9A-F]|8[0-9A-D]|9[0-9A-F]|A0|FF|8E[0-9A-F]{2}|8F[0-9A-F]{4}|(A[1-9A-F]|[B-E][0-9A-F]|F[0-9A-E])[0-9A-F]{2})*(AD|F[9A-C])(A[1-9A-F]|[B-E][0-9A-F]|F[0-9A-E])',
  'c'
);
```

`^(…)*`の部分は、該当する文字より前の文字を区切りどおりに読み飛ばします。続く`(AD|F[9A-C])(…)`が、該当する2バイトの文字です。
長い値では、正規表現の実行の上限（`regexp_time_limit`、`regexp_stack_limit`）に当たることがあります。そのときは上限を上げるか、値をアプリケーションに読み出して同じ条件で調べてください。

#### `ReplaceUnsupported`の削除

`ReplaceUnsupported`を削除しました。書けない文字を置き換える機能はなくなり、`Value`が`ErrUnencodable`を返します。
`ReplaceUnsupported`を通してから`Value`を呼んでいたコードは、次のように変わります。

| 文字 | v0.3.0（`ReplaceUnsupported`を通した場合） | 現在（`Value`） |
| --- | --- | --- |
| — U+2014、¥ U+00A5、NO-BREAK SPACE | ― U+2015、￥ U+FFE5、半角スペースに置き換えて書く | `ErrUnencodable` |
| 〜 U+301C、− U+2212、‖ U+2016、¢ £ ¬、‾ U+203E | ～ － ∥ ￠ ￡ ￢ ￣に置き換えて書く | そのまま書ける。書くバイト列はv0.3.0と同じ |
| 書けないそのほかの文字（① Ⅰ ㈱ 髙 﨑、絵文字など）と不正なUTF-8 | `?`に置き換えて書く | `ErrUnencodable`（不正なUTF-8は`ErrInvalidUTF8`） |

置き換えてから保存したい場合は、呼び出し側で置き換えてから`Value`を呼んでください。

## Errors

値の内容によるエラーは、`errors.Is`で判定できます。

| エラー | 返す場面 |
| --- | --- |
| `ErrUnencodable` | `Value`（EUC-JPモード）: EUC-JPに変換できない文字がある。最初の文字と位置は`errors.As`で`*UnencodableError`として取り出せる |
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
