#!/usr/bin/env bash
# 一時的な PostgreSQL を起動して、integration/ の統合テストを実行する。
# initdb、pg_ctl、createdb、go が PATH にあることが前提（nix develop のシェルにそろっている）。
# 引数は go test にそのまま渡す（例: scripts/integration-test.sh -race -v）。
#
# サーバーは一時ディレクトリの Unix ソケットだけで待ち受け、TCP のポートは開かない。
# 終了時（失敗や中断を含む）にサーバーを止め、一時ディレクトリを消す。
set -euo pipefail

for cmd in initdb pg_ctl createdb go; do
	if ! command -v "$cmd" >/dev/null 2>&1; then
		echo "$cmd が見つかりません。nix develop のシェルで実行してください。" >&2
		exit 1
	fi
done

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d "${TMPDIR:-/tmp}/eucstring-pg.XXXXXX")
data="$tmp/data"
port=5432
user=postgres
dbname=eucstring_test

cleanup() {
	if [ -f "$data/postmaster.pid" ]; then
		pg_ctl -D "$data" -m fast -w stop >/dev/null 2>&1 || true
	fi
	rm -rf "$tmp"
}
trap cleanup EXIT

initdb -D "$data" -U "$user" --auth=trust --encoding=UTF8 --locale=C --no-instructions >"$tmp/initdb.log" 2>&1 ||
	{ cat "$tmp/initdb.log" >&2; exit 1; }

pg_ctl -D "$data" -l "$tmp/postgres.log" -w \
	-o "-c listen_addresses='' -c unix_socket_directories='$tmp' -p $port -c fsync=off" start >/dev/null ||
	{ cat "$tmp/postgres.log" >&2; exit 1; }

createdb -h "$tmp" -p "$port" -U "$user" -E EUC_JP -l C -T template0 "$dbname"

export EUCSTRING_PG_DSN="host=$tmp port=$port user=$user dbname=$dbname sslmode=disable"
cd "$root/integration"
go test -count=1 "$@" ./...
