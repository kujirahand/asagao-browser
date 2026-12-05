#!/bin/sh
# 指定した ELF バイナリの GNU property「x86 ISA needed」が baseline
# (x86-64) を超えていないことを確認する (Issue #433)。
#
# CGO バイナリの ISA needed は、リンク時に取り込まれる glibc の
# スタートアップオブジェクト (Scrt1.o 等) が持つ FEATURE_2_NEEDED を
# そのまま引き継ぐ。x86-64-v3 向けにビルドされたディストリビューション
# (Ubuntu 26.04 の amd64v3 バリアント等) の環境でビルドすると、Go 側が
# GOAMD64=v1 でも実行ファイルが x86-64-v3 を要求してしまい、v2 以下の
# CPU では glibc ローダに "CPU ISA level is lower than required" で
# 拒否される。このスクリプトは、その状態のバイナリをリリースに
# 混ぜないためのゲートとして build-release.sh から呼ばれる。
#
# 使い方: scripts/check-isa-level.sh <binary>
#   - ISA needed の注記がない、または baseline のみ: 終了コード 0
#   - x86-64-v2 / v3 / v4 を含む: 終了コード 1
set -eu

if [ $# -ne 1 ]; then
	echo "usage: $0 <binary>" >&2
	exit 2
fi
bin=$1

if ! command -v readelf >/dev/null 2>&1; then
	echo "check-isa-level: readelf が見つからないため確認できません" >&2
	exit 1
fi

# readelf 自体が失敗した (ファイルが読めない・壊れている等) 場合は
# 「注記なし」と区別できないので、ゲートとして失敗させる。
# 注記が本当にない正常な ELF では readelf は終了コード 0 で何も出さない。
notes=$(LC_ALL=C readelf -n "$bin" 2>/dev/null) || {
	echo "check-isa-level: readelf で $bin を読めませんでした" >&2
	exit 1
}
line=$(printf '%s\n' "$notes" | grep 'x86 ISA needed:' || true)
if [ -z "$line" ]; then
	echo "check-isa-level: OK (x86 ISA needed の注記なし: $bin)"
	exit 0
fi

case "$line" in
*x86-64-v2* | *x86-64-v3* | *x86-64-v4*)
	echo "check-isa-level: $bin が baseline を超える ISA を要求しています (Issue #433):" >&2
	echo "  $line" >&2
	exit 1
	;;
esac

echo "check-isa-level: OK ($bin:$line)"
