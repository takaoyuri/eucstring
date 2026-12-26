// Package integration は、EUCString を実際の PostgreSQL に読み書きして確かめる。
//
// 環境変数 EUCSTRING_PG_DSN に、エンコーディングが EUC_JP のデータベースへの接続文字列を入れたときだけ動く。
// 一時的なサーバーを立てて動かすには、リポジトリの scripts/integration-test.sh を使う。
package integration

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/takaoyuri/eucstring"
)

const dsnEnv = "EUCSTRING_PG_DSN"

// db は、pgx のネイティブの接続と database/sql の差をそろえる。
type db interface {
	exec(ctx context.Context, q string, args ...any) error
	// labels は、1列目が text の結果を読む。
	labels(ctx context.Context, q string, args ...any) ([]string, error)
	// value は、1列目を EUCString として1行だけ読む。
	value(ctx context.Context, q string, args ...any) (eucstring.EUCString, error)
}

type nativeDB struct{ c *pgx.Conn }

func (d nativeDB) exec(ctx context.Context, q string, args ...any) error {
	_, err := d.c.Exec(ctx, q, args...)
	return err
}

func (d nativeDB) labels(ctx context.Context, q string, args ...any) ([]string, error) {
	rows, err := d.c.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (d nativeDB) value(ctx context.Context, q string, args ...any) (eucstring.EUCString, error) {
	var v eucstring.EUCString
	err := d.c.QueryRow(ctx, q, args...).Scan(&v)
	return v, err
}

type stdlibDB struct{ d *sql.DB }

func (d stdlibDB) exec(ctx context.Context, q string, args ...any) error {
	_, err := d.d.ExecContext(ctx, q, args...)
	return err
}

func (d stdlibDB) labels(ctx context.Context, q string, args ...any) ([]string, error) {
	rows, err := d.d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (d stdlibDB) value(ctx context.Context, q string, args ...any) (eucstring.EUCString, error) {
	var v eucstring.EUCString
	err := d.d.QueryRowContext(ctx, q, args...).Scan(&v)
	return v, err
}

// config は、EUCSTRING_PG_DSN の接続先に client_encoding=EUC_JP で接続する設定を返す。
func config(t *testing.T) *pgx.ConnConfig {
	t.Helper()

	dsn := os.Getenv(dsnEnv)
	if dsn == "" {
		t.Skipf("%s が設定されていないので、PostgreSQL の統合テストを飛ばします", dsnEnv)
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("%s を読めません: %v", dsnEnv, err)
	}
	cfg.RuntimeParams["client_encoding"] = "EUC_JP"
	return cfg
}

// drivers は、pgx のネイティブと database/sql の両方で f を実行する。
func drivers(t *testing.T, f func(t *testing.T, d db)) {
	cfg := config(t)

	t.Run("native", func(t *testing.T) {
		ctx := context.Background()
		c, err := pgx.ConnectConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close(ctx) })
		d := nativeDB{c}
		requireEncoding(t, d)
		f(t, d)
	})

	t.Run("stdlib", func(t *testing.T) {
		sqlDB := stdlib.OpenDB(*cfg)
		t.Cleanup(func() { sqlDB.Close() })
		// 一時テーブルを使うので、接続を1本にする。
		sqlDB.SetMaxOpenConns(1)
		sqlDB.SetMaxIdleConns(1)
		sqlDB.SetConnMaxLifetime(0)
		sqlDB.SetConnMaxIdleTime(0)
		d := stdlibDB{sqlDB}
		requireEncoding(t, d)
		f(t, d)
	})
}

func requireEncoding(t *testing.T, d db) {
	t.Helper()

	ctx := context.Background()
	got, err := d.labels(ctx, "SELECT current_setting('server_encoding') UNION ALL SELECT current_setting('client_encoding')")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"EUC_JP", "EUC_JP"}) {
		t.Fatalf("server_encoding, client_encoding = %q; EUC_JP のデータベースが要ります", got)
	}
}

// columns は、text と bytea の列それぞれで f を実行する。
// 列は、接続ごとの一時テーブル t の v（text）と b（bytea）。
func columns(t *testing.T, d db, f func(t *testing.T, col string)) {
	ctx := context.Background()
	if err := d.exec(ctx, "CREATE TEMP TABLE IF NOT EXISTS t (label text PRIMARY KEY, v text, b bytea)"); err != nil {
		t.Fatal(err)
	}
	for _, col := range []string{"v", "b"} {
		name := map[string]string{"v": "text", "b": "bytea"}[col]
		t.Run(name, func(t *testing.T) {
			if err := d.exec(ctx, "TRUNCATE t"); err != nil {
				t.Fatal(err)
			}
			f(t, col)
		})
	}
}

func insert(t *testing.T, d db, col, label string, v eucstring.EUCString) {
	t.Helper()

	if err := d.exec(context.Background(), "INSERT INTO t (label, "+col+") VALUES ($1, $2)", label, v); err != nil {
		t.Fatalf("INSERT %q: %v", v, err)
	}
}

// storedHex は、列に入ったバイトを EUCString を通さずに16進で読む。
func storedHex(t *testing.T, d db, col, label string) string {
	t.Helper()

	expr := "encode(textsend(v), 'hex')"
	if col == "b" {
		expr = "encode(b, 'hex')"
	}
	got, err := d.labels(context.Background(), "SELECT "+expr+" FROM t WHERE label = $1", label)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("label %q の行が %d 行あります", label, len(got))
	}
	return got[0]
}

func scan(t *testing.T, d db, col, label string) eucstring.EUCString {
	t.Helper()

	v, err := d.value(context.Background(), "SELECT "+col+" FROM t WHERE label = $1", label)
	if err != nil {
		t.Fatalf("SELECT %q: %v", label, err)
	}
	return v
}

func search(t *testing.T, d db, col string, key eucstring.EUCString) []string {
	t.Helper()

	got, err := d.labels(context.Background(), "SELECT label FROM t WHERE "+col+" = $1 ORDER BY label", key)
	if err != nil {
		t.Fatalf("WHERE %s = %q: %v", col, key, err)
	}
	return got
}

// glyphs は、Value が WHATWG の側の字と同じバイトで書く9字。
var glyphs = []struct {
	jis, whatwg rune
	hex         string
}{
	{0x301C, 0xFF5E, "a1c1"}, // 〜 → ～
	{0x2212, 0xFF0D, "a1dd"}, // − → －
	{0x2016, 0x2225, "a1c2"}, // ‖ → ∥
	{0x00A2, 0xFFE0, "a1f1"}, // ¢ → ￠
	{0x00A3, 0xFFE1, "a1f2"}, // £ → ￡
	{0x00AC, 0xFFE2, "a2cc"}, // ¬ → ￢
	{0x203E, 0xFFE3, "a1b1"}, // ‾ → ￣
	{0x00A5, 0xFFE5, "a1ef"}, // ¥ → ￥
	{0x2014, 0x2015, "a1bd"}, // — → ―
}

func label(r rune) string { return fmt.Sprintf("U+%04X", r) }

// 9字は JIS の側の字も WHATWG の側の字も同じバイトで保存され、読むと WHATWG の側の字になり、
// どちらの字で検索しても両方の行に一致する。
func TestPostgres_JISGlyphs(t *testing.T) {
	drivers(t, func(t *testing.T, d db) {
		columns(t, d, func(t *testing.T, col string) {
			for _, g := range glyphs {
				for _, r := range []rune{g.jis, g.whatwg} {
					insert(t, d, col, label(r), eucstring.EUCString(string(r)))
				}
			}
			for _, g := range glyphs {
				want := []string{label(g.jis), label(g.whatwg)}
				slices.Sort(want)
				for _, r := range []rune{g.jis, g.whatwg} {
					if got := storedHex(t, d, col, label(r)); got != g.hex {
						t.Errorf("%c U+%04X を保存したバイト = %s; want %s", r, r, got, g.hex)
					}
					if got := scan(t, d, col, label(r)); got != eucstring.EUCString(string(g.whatwg)) {
						t.Errorf("%c U+%04X を読んだ値 = %q; want %q", r, r, got, string(g.whatwg))
					}
					if got := search(t, d, col, eucstring.EUCString(string(r))); !slices.Equal(got, want) {
						t.Errorf("%c U+%04X で検索した行 = %q; want %q", r, r, got, want)
					}
				}
			}
		})
	})
}

// 〜 を含む値は、〜 と ～ のどちらを鍵にしても同じ行に一致する。
func TestPostgres_SearchWaveDash(t *testing.T) {
	drivers(t, func(t *testing.T, d db) {
		columns(t, d, func(t *testing.T, col string) {
			insert(t, d, col, "wave", "12月29日〜1月3日")
			insert(t, d, col, "other", "12月29日-1月3日")
			for _, key := range []eucstring.EUCString{"12月29日〜1月3日", "12月29日～1月3日"} {
				if got := search(t, d, col, key); !slices.Equal(got, []string{"wave"}) {
					t.Errorf("%q で検索した行 = %q; want [wave]", key, got)
				}
			}
		})
	})
}

// 書けない字を含む値は、ErrUnencodable になり、最初の書けない字と位置を取り出せて、行は入らない。
func TestPostgres_Unencodable(t *testing.T) {
	tests := []struct {
		value  string
		rune   rune
		offset int
	}{
		{"寿司🍣", '🍣', 6},
		{"𠮷野家", '𠮷', 0},
		{"〜🍣𠮷🍣", '🍣', 3},
	}

	drivers(t, func(t *testing.T, d db) {
		columns(t, d, func(t *testing.T, col string) {
			ctx := context.Background()
			for _, tt := range tests {
				err := d.exec(ctx, "INSERT INTO t (label, "+col+") VALUES ('bad', $1)", eucstring.EUCString(tt.value))
				if !errors.Is(err, eucstring.ErrUnencodable) {
					t.Errorf("%q: err = %v; want ErrUnencodable", tt.value, err)
				}
				var ue *eucstring.UnencodableError
				if !errors.As(err, &ue) {
					t.Errorf("%q: UnencodableError を取り出せません: %v", tt.value, err)
				} else if ue.Rune != tt.rune || ue.Offset != tt.offset {
					t.Errorf("%q: Rune, Offset = %q, %d; want %q, %d", tt.value, ue.Rune, ue.Offset, tt.rune, tt.offset)
				}
				got, err := d.labels(ctx, "SELECT label FROM t")
				if err != nil {
					t.Fatal(err)
				}
				if len(got) != 0 {
					t.Errorf("%q: 行が入りました: %q", tt.value, got)
				}
			}
		})
	})
}

// 普通の日本語は、EUC-JP のバイトで保存され、読むと元の値に戻る。
func TestPostgres_RoundTrip(t *testing.T) {
	tests := []struct {
		value, hex string
	}{
		{"漢字", "b4c1bbfa"},
		{"ひらがな", "a4d2a4e9a4aca4ca"},
		{"カタカナ", "a5aba5bfa5aba5ca"},
		{"ｶﾅ", "8eb68ec5"},
		{"①", "ada1"},
		{"髙", "fce2"},
		{"ABC 123", hex.EncodeToString([]byte("ABC 123"))},
		{"", ""},
	}

	drivers(t, func(t *testing.T, d db) {
		columns(t, d, func(t *testing.T, col string) {
			for i, tt := range tests {
				l := fmt.Sprint(i)
				insert(t, d, col, l, eucstring.EUCString(tt.value))
				if got := storedHex(t, d, col, l); got != tt.hex {
					t.Errorf("%q を保存したバイト = %s; want %s", tt.value, got, tt.hex)
				}
				if got := scan(t, d, col, l); got != eucstring.EUCString(tt.value) {
					t.Errorf("%q を読んだ値 = %q", tt.value, got)
				}
				if got := search(t, d, col, eucstring.EUCString(tt.value)); !slices.Equal(got, []string{l}) {
					t.Errorf("%q で検索した行 = %q; want [%s]", tt.value, got, l)
				}
			}
		})
	})
}
