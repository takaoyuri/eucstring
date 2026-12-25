<?php
// PHP の mbstring 'EUC-JP' の変換結果を全件書き出します。php_test.go の期待値（SHA-256）はこの出力から作ります。
//
// 使い方（リポジトリの internal/eucjp で実行）:
//
//   docker run --rm --user "$(id -u):$(id -g)" -v "$PWD/testdata/php:/w" -w /w php:8.5-cli php dump.php /w/out
//   sha256sum testdata/php/out/decode.tsv testdata/php/out/encode.tsv
//
// decode.tsv: 入力のバイト列と、mb_convert_encoding($s, 'UTF-8', 'EUC-JP') の結果を、どちらも 16 進で書きます。
//   不正なバイト列は既定の代替文字 '?' になります。
//   入力は、任意の 1 バイト、任意の 2 バイト、その後ろに 'A' を付けたもの、0x8F と任意の 2 バイト、
//   その後ろに 'A' を付けたもの、の順です（php_test.go の decodeInputs と同じ順）。
// encode.tsv: U+0000–U+10FFFF（サロゲートを除く）の各文字を 'EUC-JP' に変換した結果を 16 進で書きます。
//   変換できない文字は '-' です。

$out = $argv[1];
@mkdir($out, 0755, true);

$f = fopen("$out/decode.tsv", 'w');
for ($a = 0; $a < 256; $a++) {
    $seqs = [chr($a)];
    for ($b = 0; $b < 256; $b++) {
        $seqs[] = chr($a).chr($b);
        $seqs[] = chr($a).chr($b).'A';
        $seqs[] = "\x8F".chr($a).chr($b);
        $seqs[] = "\x8F".chr($a).chr($b).'A';
    }
    foreach ($seqs as $s) {
        fwrite($f, bin2hex($s)."\t".bin2hex(mb_convert_encoding($s, 'UTF-8', 'EUC-JP'))."\n");
    }
}
fclose($f);

mb_substitute_character('none');
$f = fopen("$out/encode.tsv", 'w');
for ($cp = 0; $cp <= 0x10FFFF; $cp++) {
    if ($cp >= 0xD800 && $cp <= 0xDFFF) {
        continue;
    }
    $r = mb_convert_encoding(mb_chr($cp, 'UTF-8'), 'EUC-JP', 'UTF-8');
    fwrite($f, sprintf("%X\t%s\n", $cp, $r === '' ? '-' : bin2hex($r)));
}
fclose($f);

fwrite(STDERR, 'PHP '.PHP_VERSION."\n");
