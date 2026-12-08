# Issue #548 調査: Yahoo!ニュース記事がハイドレーション成功後に削除される件

- 調査日: 2026-12-08
- 対象コード: 最新 origin/main `fdec11b`（PR #545 マージ済み）から作ったワークツリー `~/workspace/asagao-548-work`、計測ブランチ `measure/article-vanish-548`（コミット済み、main へは入れない）
- 対象ページ: Yahoo!ニュース記事 https://news.yahoo.co.jp/articles/3219bc337b501a15fd44fd42d653566687e90cb4
- 先行調査: `~/workspace/asagao-418b-work/INVESTIGATE-418-PART2.md`（記事消滅は #418/#423 と独立、削除主体は未特定、という結論）
- 再現: ローカルミラー（SSR HTML＋article.js/template.js/domain.js、前段資材を `/tmp/asagao548/mirror/` にコピーして再利用）で決定的に再現

## 結論（先に要点）

**削除の主体は React 自身で、理由は Error Boundary によるフォールバックである。根本原因は Sobek の `Number.prototype.toLocaleString` 実装がロケール引数を radix と誤解釈して RangeError を投げること。**

因果連鎖（全て実測で裏付け済み）:

1. MAIN ルート（container = `MAIN#contents`）のハイドレーション claim は全成功する（前段調査どおり）。
2. ハイドレーション後、ストア更新をきっかけに記事モジュールの同期再描画が走る（Scheduler の MessageChannel 経由で外側コミット → その末尾の flushSyncCallbacks → performSyncWorkOnRoot → コミット、という JS スタックを捕捉）。
3. 再描画中、記事の**リアクション件数フォーマッタ**が `(340).toLocaleString("ja-JP")` を呼ぶ（template.js 内の実コード: `t<1e5 ? \`${t.toLocaleString("ja-JP").split(".")[0]}\` : "99,999+"`）。
4. Sobek では `Number.prototype.toLocaleString` が `Number.prototype.toString` と**同一の Go 実装**（builtin_number.go:209 で両者が同じ `numberproto_toString` に登録）に付け替えられており、第1引数を radix として解釈する。`"ja-JP"` は ToInteger で NaN → 0 となり、**RangeError: toString() radix argument must be between 2 and 36** を投げる。ブラウザでは当然 throw しない。
5. モジュール単位の Error Boundary（class `ie`、`getDerivedStateFromError` で `{hasError:true}` を返し、エラー時は **null を描く**。`it` が各モジュールをこの境界で包む設計）がこれを捕捉し、記事モジュール（function component `ml`）を描かなくなる。
6. React が旧サブツリーを commitDeletion で削除し、`DIV#contentsWrap.removeChild(article#uamods)` が実行される（Go 側計測で捕捉）。見出し・本文が消える。

検証（仮説の反証テスト）: ページ先頭で `Number.prototype.toLocaleString` をブラウザ相当（3桁区切り）に差し替えるポリフィルを入れると、**BOUNDARY-CAUGHT 0件・削除 0件となり、最終 DOM に article#uamods と見出し・本文が残る**ことを確認した（複数回）。

## 1. 削除主体と経路の特定（エンジン側計測）

JS 側からは `Node.prototype.removeChild` が存在せず捕捉できない（前段調査）ため、Go 側の DOM 結合に計測を入れた。

- childList の removed レコードを発生させる箇所は結合内に3箇所しかないことをコードで確認: `detach`（dom_sobek.go、removeChild/remove/insertChild の移動/replaceWith が経由）、`setInnerHTML`（innerhtml_sobek.go）、`setTextContentMutating`（mutation_sobek.go、textContent/replaceChildren が経由）。
- 計測ブランチでこの3箇所にフックを入れ、article#uamods を切り離す操作があれば API 名・親パス・JS スタック・Go スタックを stderr に出すようにした（`ASAGAO_MEASURE548=1` で有効化。新規ファイル `internal/scripting/measure548_sobek.go`）。

捕捉結果（ミラー実行、複数回で同一）:

```
[MEASURE548] api=detach parent=DIV#contentsWrap < DIV#yjnMain < MAIN#contents < DIV < DIV#wrapper < BODY < HTML node=ARTICLE#uamods
```

- Go スタック: `installDocument` の **removeChild クロージャ**（dom_sobek.go）→ `detach`。innerHTML/textContent 経由ではない。
- JS スタック: 呼び出し元は article.js 内の React 本番ビルドで、該当箇所のコードは commitDeletion のホスト要素削除そのものだった:
  `…8===e.nodeType ? e.parentNode.removeChild(r) : e.removeChild(r)…`（ll/la = commitDeletionEffects の再帰、lu/lc = commitMutationEffects）。
- スタック末尾: Scheduler（MessageChannel のポートコールバック `M`/`k`、article.js 7行目モジュール）→ performConcurrentWorkOnRoot → commitRoot → 末尾の flushSyncCallbacks（`ir`）→ performSyncWorkOnRoot（`l0`、bound）→ commitRoot（`st`）→ commitMutationEffects → commitDeletion。つまり「外側のコミット完了時にキューされていた同
...[truncated 5593 chars]