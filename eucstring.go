package eucstring

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/takaoyuri/eucstring/internal/eucjp"
)

// errors.Is で判定するためのエラー。メッセージは既存の文言を保つため、"EUCString: " の接頭辞を付けて包んで返す。
var (
	// ErrInvalidUTF8 は値が不正なUTF-8であることを表す（UTF-8モードのScan/ScanText、Value）。
	ErrInvalidUTF8 = errors.New("value is not valid UTF-8")
	// ErrUnencodable は値にEUC-JPへ変換できない文字が含まれることを表す（Value）。
	// 最初の文字とその位置は、errors.As で *UnencodableError として取り出せる。
	ErrUnencodable = errors.New("failed to convert UTF-8 to EUC-JP")
)

// EUCString はEUC-JPエンコードされたデータベースの文字列をUTF-8に変換する型
type EUCString string

// Scan はdatabase/sqlのScannerインターフェースを実装
func (e *EUCString) Scan(src any) error {
	if src == nil {
		*e = ""
		return nil
	}

	var utf8Str string
	var err error
	switch v := src.(type) {
	case []byte:
		utf8Str, err = decode(v)
	case string:
		utf8Str, err = decode(v)
	default:
		return fmt.Errorf("EUCString: unsupported type: %T", src)
	}
	if err != nil {
		return fmt.Errorf("EUCString: failed to decode database value: %w", err)
	}

	*e = EUCString(utf8Str)
	return nil
}

// ScanText はpgx/v5のTextScannerインターフェースを実装
func (e *EUCString) ScanText(v pgtype.Text) error {
	if !v.Valid {
		*e = ""
		return nil
	}

	utf8Str, err := decode(v.String)
	if err != nil {
		return fmt.Errorf("EUCString: failed to decode database value: %w", err)
	}

	*e = EUCString(utf8Str)
	return nil
}

// Value はdatabase/sql/driverのValuerインターフェースを実装
func (e EUCString) Value() (driver.Value, error) {
	if isUTF8Mode() {
		if !utf8.ValidString(string(e)) {
			return nil, fmt.Errorf("EUCString: %w", ErrInvalidUTF8)
		}
		return string(e), nil
	}

	// UTF-8からEUC-JPに変換して保存
	eucData, err := eucjp.Encode(string(e))
	if err != nil {
		// 不正なUTF-8は、変換できない文字より前にあっても後ろにあっても ErrInvalidUTF8 にする
		// （エンコーダは不正なUTF-8も「変換できない文字」として返すため、ここで見分ける）。
		if !utf8.ValidString(string(e)) {
			return nil, fmt.Errorf("EUCString: %w", ErrInvalidUTF8)
		}
		if ue, ok := errors.AsType[*eucjp.UnencodableError](err); ok {
			err = &UnencodableError{Rune: ue.Rune, Offset: ue.Offset}
		}
		return nil, fmt.Errorf("EUCString: %w: %w", ErrUnencodable, err)
	}
	return eucData, nil
}

func decode[T string | []byte](data T) (string, error) {
	if isUTF8Mode() {
		s := string(data)
		if !utf8.ValidString(s) {
			return "", ErrInvalidUTF8
		}
		return s, nil
	}

	return eucjp.Decode(data), nil
}

// String はstringerインターフェースを実装
func (e EUCString) String() string {
	return string(e)
}

// MarshalJSON はJSONマーシャリングを実装
func (e EUCString) MarshalJSON() ([]byte, error) {
	return json.Marshal(string(e))
}

// UnmarshalJSON はJSONアンマーシャリングを実装
func (e *EUCString) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*e = ""
		return nil
	}

	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}

	*e = EUCString(s)
	return nil
}
