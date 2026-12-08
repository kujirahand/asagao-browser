# ブラウザの作り方 ― html2pdf-go を核にした自作ブラウザ「アサガオ」の開発記録

[English](building-a-browser.md) | 日本語

この文書は、自作ブラウザ「アサガオ」がどう作られてきたかの開発記録です。何を土台にし、何を作り、何ができて、何に引っかかったかを、作業の順に書きます。設計の詳細は [architecture-ja](architecture-ja.md) と [reference-ja](reference-ja.md) を参照してください。

## 0. 出発点 ― レイアウトエンジンはもうあった

アサガオの土台は、純 Go の HTML→PDF/PNG 変換エンジン html2pdf-go です。HTML のパース、CSS の適用、行折り返しやページ分割を含むレイアウト、描画命令（テキスト・矩形・線・画像）への変換までが揃っていました。

ブラウザに足りないのは、その先です。

- 画面に表示し、スクロールできること
- リンクをクリックして移動できること
- http/https でページを取りに行けること
- クッキーを保持できること
- フォームを表示し、入力し、送信できること
- （将来）JavaScript を実行できること

方針は「既存のパイプラインを核として再利用する」ことです。ブラウザの部品を周りに足し、足りない表示機能（フォーム部品など）はエンジン側にも拡張していきました。エンジンがページを描画命令の列に変換するので、表示先は PDF でも PNG でも GUI でもよい、という作りが効きました。

なお、このリポジトリは Go の internal パッケージの規則（internal は、その親ディレクトリ配下からのみ import できる）から、ブラウザ側のコードをエンジンと同じツリーに置く必要があり、html2pdf-go を土台にしたフォーク構成になっています。エンジンの更新は上流の kujirahand/html2pdf-go から取り込みます。

## 1. プラットフォーム選び ― Gio の採用と日本語入力の検証

表示と入力の土台には Gio（gioui.org）を採用しました。候補だった SDL3 との比較は次のとおりです。

| | Gio | SDL3 |
| --- | --- | --- |
| 日本語入力（IME） | Editor ウィジェットに完成品が付く | テキスト入力と IME のイベントは提供されるが、編集ウィジェット、composition の表示、カーソルや選択の統合は自前になる |
| テキスト整形 | エンジンと共有しやすい | 別途用意する |
| 配布 | 単一バイナリとして配布できる | C ライブラリの同梱が要る |
| 実績・将来性 | 発展途上 | 圧倒的に大きい |

決め手は IME です。ブラウザのアドレスバーやフォーム入力で日本語が打てなければ実用になりません。

採用前に、Linux の仮想環境（Xvfb + IBus + Mozc）で Gio の Editor に合成キー入力を送り、「nihongo」→「にほんご」、「kanji」→変換→「感じ」の確定まで通ることを実地に確認しました。途中で分かった注意点:

- `XMODIFIERS` に `@im=ibus` が含まれていないと、IBus に接続できず無言で失敗する
- mozc_server は root では動かない（テスト用ユーザーが要る）
- 合成入力では Space が変換キーとして効かず、Henkan キーで変換が始まった。Mac の実キーボードでの Space 変換は未検証のまま残っている

## 2. 最初の表示 ― 描画命令を Gio のベクター描画へ

エンジンの出力（layout.Page のアイテム列）を Gio の描画命令に翻訳する internal/giobackend を作り、internal/viewer が窓に表示します。当初はエンジンの PNG 出力を画像として貼ってスクロールする実験から入り、次にベクター描画版（グリフのアウトラインを直接描く）に置き換えました。

リンクは、エンジンがもともと `Page.Links`（リンク矩形の一覧）を出力していたおかげで、クリック判定を足すだけで遷移できるようになりました。

副産物として、`<hr>` が何も描かれない問題を見つけました。原因は UA スタイルシートに hr の規則が無く、インライン要素として Item が生成されなかったことです。UA 既定に `hr { display: block; margin: 0.5em auto; border: 1px inset #808080 }` を足して直しました（上流の Issue #79 / PR #80）。

## 3. ネットワーク対応 ― 「ローカル化」方式

http/https の表示は、エンジンにネットワークを教えるのではなく、取得側で完結させる方式にしました。internal/netload が:

1. ページを取得し、文字コードを UTF-8 に変換する
2. リンクされた CSS を取得して `<style>` に埋め込み、CSS 内の `url()` の指す画像なども取得する
3. 取得した資源を一時フォルダにファイルとして置き、HTML 内の参照をローカルファイルへ書き換える
4. あとは従来のローカルファイル用パイプラインにそのまま渡す

ビューアはリンククリックで実際に遷移し、履歴と「戻る」（Alt+Left）を持ちます。履歴はタブごとに持ちます（Issue #399）。ここで踏んだ問題:

- **読み終わっても画面に出ない**: Gio は静止していると FrameEvent が来ないため、非同期の読み込みが終わっても再描画されません。完了時に `w.Invalidate()` を呼ぶのが必須でした
- **履歴の確定タイミング**: 読み込みに失敗したページまで履歴に入れてはいけないので、履歴インデックスは「読み込みが成功して画面に適用できた時点」でのみ進める規律にしました
- **クリックした URL の平文ログ**: 初期実装がクリック先をログファイルに書いていて、プライバシー上よくないので廃止しました
- **リクエスト洪水への安全弁**: ブラウザはサーバーを叩き続けてはいけません。ページのスクリプトは fetch/XHR でポーリングしたり、EventSource を再接続したり、`location.reload()` をループさせたりできてしまいますし、429（Too Many Requests）はサーバーからの「控えてほしい」という合図です。Asagao の方針として、同一の in-flight な GET は合体させる、リトライと再接続はバックオフする（`Retry-After` を尊重する）、同一ホストへの短時間の繰り返しリクエストには間隔を空ける、という安全弁を入れます。調査は Issue #142 で追跡していて、最初の発見は「EventSource が 429 の `Retry-After` を無視して数秒ごとに再接続し続ける」「同時発火した同一 URL の `fetch()` が合体されない」でした

## 4. 計画の立て直し ― 大きな計画を小さな Issue に割る

ネットワーク対応の時点で「クッキー → フォーム → キャッシュ → JavaScript」の大まかな道筋はありましたが、実装前に計画全体をレビュー（Claude Code Opus）し、実コードと照らして直しました。主な修正:

- **順序の変更**: キャッシュはフォームの前提ではない（そして一番難しい）ので、フォームの後へ移動
- **クッキー永続化の方式変更**: 当初案の「cookiejar を JSON に保存」は、標準ライブラリの cookiejar に中身を取り出す API が無く、その方法では保存できませんでした。Set-Cookie を通信層で記録し、起動時に jar へ入れ直す方式に変更
- **ビルドタグの名前**: JavaScript 用に考えていたタグ `js` は GOOS=js と衝突するので `asagao_js` に変更
- **フォーム初段の範囲**: MediaWiki のログインには hidden のトークンが必須なので、「hidden と password は最初から含める」ことにした

計画は Issue #2 に集約し、機能ごとの小 Issue を #3〜#22 に分けました。以降は「1 Issue = 1 PR」で進めています。

## 5. クッキー ― jar の配線と永続化

- C-1: 標準の cookiejar（publicsuffix 付き）を既定クライアントにし、ページとサブリソースでクッキーを共有する
- C-2: Set-Cookie を RoundTripper で記録してファイルに保存し（0600、アトミックな書き換え、期限のあるものだけ）、起動時に jar へ再投入する

途中の発見と問題:

- **Secure クッキーのテストとループバック**: テストを書く中で、127.0.0.1 宛てには http でも Secure クッキーが送られてしまうことが分かった。そのため Secure のテストは、ループバックでないホスト名をテストサーバーへ向けて書く必要があった
- **終了時に消えるクッキー**: 保存を 200ms 遅延させていたため、終了直前のクッキーが書かれる前にプロセスが終わる問題をレビューで指摘された。終了時に書き出す FlushPending を追加した
- **記録キーの不一致**: host-only クッキーと `Domain=<ホスト>` のクッキーが別記録になり、古い値が蘇る可能性があった。jar と同じ（名前・ドメイン・パス）識別に統一した

実地確認は、クッキーを発行するローカルサーバーを立て、1回目の起動で保存され、2回目の起動（別プロセス）で送り返されることを画面で確認しました。

## 6. フォームの描画 ― 部品を「置換要素」として描く

エンジンはフォーム部品を一切描いていませんでした（大きさゼロ）。F-1 では、`<img>` の仕組みに倣って input / select / textarea / button をインラインの置換要素としてレイアウトし、既存の描画プリミティブ（塗り・線・角丸・テキスト）だけで静的に描くようにしました。新しい描画命令を作らなかったので、PDF・PNG・Gio の全部にそのまま出ます。

- テキスト欄は value、password は伏せ字、checkbox / radio は選択状態、select は選択中の項目、ボタンはラベルを表示。値が空なら placeholder をグレーで表示
- 大きさは size / cols / rows 属性とフォント計測から決め、CSS の width / height があれば img と同じ規則で優先
- input type=hidden は何も描かない

レビューで直した問題:

- **極小サイズで負の矩形**: CSS で width: 2pt などを指定すると、内側の印の大きさが負になって不正な描画命令が出た。内側寸法を 0 でクランプし、入らない印は描かないようにした
- **hidden が「内容あり」と数えられていた**: 空白判定で hidden も内容扱いだったのを直した。なお「hidden だけの段落に段落マージン分の余白が残る」のは、空の段落でも同じになるエンジン全体の空ブロックの振る舞いで、hidden 固有の問題ではないことを切り分けて確認した

## 7. 部品の公開 ― layout.Page.Controls

ビューアが部品の上に Gio のウィジェットを重ねるには、「どのノードがページのどこに描かれたか」が要ります。F-2 では Links と同じ仕組み（専用プリミティブでページネーションまで運ぶ）で `Page.Controls` を追加しました。各 Control は DOM ノード、種類（Kind）、ページ相対の矩形を持ちます。

hidden は描画されないので、当初は寸法計算の副作用で集めていましたが、レビューで「display:none の祖先の下にある hidden が漏れる」「順序が文書順にならない」と指摘され、文書ツリーを直接走査する方式に作り替えました。各ページの Controls は文書順であること、hidden は矩形ゼロで1ページ目に文書順に混ぜて載ることを API の契約としてコメントに明記しています。

## 8. 送信の組み立て ― internal/form

F-3 では、送信ボタンが押されたときに「ブラウザが何を送るか」を組み立てる純粋なパッケージ internal/form を作りました（送信自体は F-5）。

- フォームオーナーの解決（form 属性 → 祖先の form）
- successful controls の収集: disabled、disabled な fieldset の子孫（最初の legend の中は例外）、未チェックの checkbox / radio、押されていない送信ボタン、datalist の中の部品を除く。select は選択中の option、image の送信ボタンは name.x / name.y。dirname の追加エントリや、hidden の _charset_ のような仕様の細部にも合わせた
- 符号化: GET（クエリは置き換え、フラグメントは保持）、application/x-www-form-urlencoded、text/plain。改行は CRLF に正規化
- multipart/form-data はこの段階では専用のエラーを返し、実装は後の F-8 に送った（15節）
- ビューア側の編集値を差し替えるための Edits（値と checked の上書き）も用意し、F-4 以降が使えるようにした

## 9. 進め方 ― 実装と検証の分担、ミューテーションテスト

このプロジェクトの作業の型は次のとおりです。

- 実装は Claude Code Sonnet か Codex Terra に任せ、こちらは検証に徹する
- PR を作る前にテストを厚く入れ、さらに**ミューテーションテスト**（実装にわざとバグを入れて、テストが落ちるか確認する）で「効いていないテスト」を見抜く
- レビューは agy / Codex Terra / Codex Sol など別のモデルに頼み、指摘は鵜呑みにせず実コードと実測で裏取りしてから直す。裏取りの結果「一部だけ正しい」「エンジン全体の既存の振る舞いだった」と分かることもある（6節の hidden の件）
- PR のマージはユーザーの承認を得てから。マージ後は main の実物で確認する

## 10. ハマりどころ集

- **vulkan/vulkan.h が無くてテストが落ちる**: Gio を import するだけで C のヘッダが要る環境があった。GUI を `browser` ビルドタグの内側に分離し、通常の `go test ./...` が通るようにした（ビルドは `-tags 'novulkan browser'`）
- **分割できない巨大ブロックは1ページ目に留まる**: ページ分割は「割れる場所」でのみページを増やす。2000pt の空 div を置いても2ページ目に送れない。テストで2ページ目を作るには段落を積む
- **テキストアイテムは要素境界で分かれる**: 「レイアウトが変わらないこと」の検証は、アイテムの個数ではなく文字の位置（ベースラインと開始位置）で比べる
- **cookiejar に取り出し API が無い**: 5節のとおり。標準ライブラリの「できる・できない」は計画段階で実物を確認する

## 11. 中途半端な JS サポート ― エラーが出まくって、ほとんど何もできなかった

JavaScript の部分対応は「部分的に動く」にはならなかった。API が1つ無いだけで、そのスクリプト全体が例外で止まるからである。

- `el.style` / `el.classList` が無く、ハンバーガーメニューが開かない（Issue #66）
- `element.dataset` や `classList` が undefined で落ち、対応していないセレクタで `querySelector` が例外になる（Issue #115、brave.com のエラーログ）
- ライブラリはブラウザ API の存在を前提に判定を行うため、存在チェックに答えるだけのスタブが無いことでも落ちた（Issue #77）

静的な表示だけはされるので「表示はできている」ように見えるが、メニュー・検索・動的な読み込みといった対話的な部分はほぼ全滅だった。JS を入れた初期の段階では、実在のサイトを開いてもエラーログが流れ続けるばかりで、スクリプトでできることはほとんど何もなかった。

そこで進め方を変えた。仕様書の順に API を揃えるのではなく、実在のサイトを開いてエラーログを集め、実際に踏んだ API から順に実装する（Issue #77、#92、#115、#121）。教訓は、JS サポートは「対応した API の数」ではなく「実ページのスクリプトが最後まで走るか」で測るべきだということである。

## 12. レイアウトの崩れ ― 簡単なページもほとんど壊れて表示された

レイアウト側も同じだった。見た目が「簡単」なページでも、今どきのページは flex レイアウトを前提に書かれている。flex が無い間は、横並びの要素が縦に崩れ、float した要素に本文が重なるなど、実ページのほとんどが壊れて表示された。

- flex コンテナの中で float が効かず、画像の横に回り込むはずのテキストが重なった（Issue #83、kujirahand.com/wiki のクジラの SVG）
- `@media` が効かず、画面用と印刷用・モバイル用のスタイルが混ざって適用された
- `var()` 未対応で、色や余白の指定そのものが消えた（Issue #99）

Flexbox（Issue #98）と `@media` / `var()`（Issue #99）を実装して、ようやく実ページが「だいたい正しく」見えるようになった。エンジンの不足は1機能ずつの欠けとしては見えず、ページ全体の崩れとして現れる。「簡単なページ」は存在せず、現代のページは flex・メディアクエリ・カスタムプロパティを前提にしている。レイアウトの優先順位も、実ページで何が使われているかで決めるのが正しかった。

## 13. Webアプリは動かなかった ― 表示できることと使えることは違う

記事や文書のページは、HTML と CSS が届けばだいたい終わりである。ところが Webアプリは違う。最初に届く HTML は起動用の殻にすぎず、アプリ本体はそのあと JavaScript が組み立てる。試しに今どきの Webアプリを開いてみると、ほとんどのものがエラーで止まり、動かなかった。

- **起動すらしない**: 初期の HTML には本文がほとんど無く、スクリプトが DOM を組み立てて初めて画面になる。起動の途中で未対応の API を1つ踏むだけで例外になり、白い画面か、読み込み中の表示のまま止まった。文書のページなら本文だけでも読めるという逃げ場が、Webアプリには無い
- **データが来ない**: 一覧や本文は表示後に `fetch` / `XMLHttpRequest` で取りに行くものが多い。`fetch` が未対応だった時期（J-4）には、画面の枠だけが出て中身が永遠に現れなかった
- **操作しても進まない**: Webアプリの画面遷移はリンクをたどるのではなく、`history.pushState` や `location` の操作と DOM の書き換えで進む。入力への反応、保存、状態の保持も `localStorage` などの API 前提で、どれか1つが例外になれば、その先の操作は全部止まる
- **起動時の存在チェックで落ちる**: アプリやライブラリは起動時にブラウザ API の有無をまとめて調べる。`crypto` が無くて `ReferenceError: crypto is not defined` になったのはその一例である（Issue #80）。使わない機能の API でも、無いだけで起動全体が失敗することがある

つまり Webアプリは「一部が動かない」にはならず、動くか動かないかのどちらかだった。前提にしている実行環境の部品が一通りそろうまでは 0 点で、1つ欠けるごとに別のアプリが別の場所で止まる。ほとんどの Webアプリでエラーが出て動かなかったのは、個別のバグの集まりというより、その敷居をまだ越えていなかったということである。

教訓は、Webアプリの対応は「ページが表示できるか」ではなく「アプリが起動して、データが表示され、操作できる状態まで届くか」で測るべきだということである。`fetch` と `innerHTML`（Issue #92）、Web Storage（Issue #62）、Web Crypto の基本セット（Issue #80）のように、アプリの前提になる部品を1つずつ足していったのはこのためである（そろってきた部品は15節）。それでも、日常的に使う Webアプリがそのまま使えるまでの距離は、文書ページが読めるようになるまでの距離よりずっと長い。

## 14. Seleniumの仕組みを作った ― 自動で操作できて初めて、テストできる

Seleniumの仕組みを作りました（Issue #287）。段階1は `gao run script.js` で、利用者の JavaScript から `driver.get` / `findElement` / `click` / `sendKeys` / `wait` といった Selenium 風の API でアサガオを操作できるようにしたものです。段階2は `gao serve` で、W3C WebDriver プロトコルのサブセットを話すサーバー（`127.0.0.1:9515`、起動時に生成するトークン必須、セッションは1つ）として立て、Python と Node.js の本物の Selenium クライアントから操作できるようにしました。検証の柱は、その実クライアントでのエンドツーエンドテストが通ることです（PR #300）。詳しい使い方は [Selenium/WebDriver ガイド](selenium-webdriver-ja.md) にあります。

これで、Webアプリのテストが自動化できるようになります。ページを開く、フォームに入力する、ボタンを押す、遷移先の文言を読む、スクリーンショットを撮る、といった確認を、スクリプトに書いて何度でも同じ手順で繰り返せるからです。前節のとおり Webアプリは「表示できる」だけでは足りず、起動して、データが表示され、操作できることまでが勝負でした。その到達点を人手の目視だけで確かめていたのでは、機能を足すたびに確認箇所が増え、直したはずのものが別の変更で壊れても気づけません。

自動処理はブラウザの仕組みを作る上で欠かせない機構だと理解できた。ブラウザは人が眺めて操作するものですが、作る側にとっては「プログラムから操作できること」自体が完成度の一部なのです。操作できればテストでき、テストできれば壊さずに前に進めます。

これで、完成度をアップさせるぞー。

## 15. 現在地と残り

できていること:

- ページの表示（ベクター描画、スクロール、リンク遷移、履歴）
- ネットワーク取得（CSS・画像の取り込み、文字コード変換、リダイレクト）
- クッキーの送受信と永続化
- フォーム部品の描画と、部品位置の公開（Page.Controls）
- フォーム送信内容の組み立て（internal/form）
- ビューアでのテキスト入力（F-4）
- ビューアでの checkbox / radio のクリック操作と、internal/form の状態モデル（F-5）
- ビューアで select（ドロップダウン）を操作する（F-6）
- 送信の実行と応答への遷移。ローカルテストサーバーのログインフォーム（hidden トークン、資格情報、セッションクッキー、リダイレクト）で通し確認済み（F-7）
- multipart/form-data の組み立て: テキストパートと、Edits.Files で渡された内容を持つファイルパート。ファイル未選択ならブラウザと同じく空のファイルパートを送る。ローカルサーバーで受信確認済み（F-8）。ビューアのファイル選択 UI は今後
- HTTP キャッシュ: 方針関数（K-1）、ディスクストア（K-2）、再検証と無効化のあるトランスポート（K-3）、ビューアへの配線（K-4: Ctrl+R で再読み込み、戻る操作ではキャッシュを使う）。2 回目の起動でリクエストが 0 件になることを通し確認済み

- DOM の読み取り API（J-2）: スクリプトから読み取り専用の `document`（`getElementById`、`querySelector`、`querySelectorAll`、`body`、`documentElement`、`title`）と要素オブジェクト（`tagName`、`id`、`textContent`、`getAttribute`、`hasAttribute`）が使える。`window` はグローバル自身の別名。セレクタは internal/css（`CompileSelector`）でコンパイルする。使えるのはタグ・`.class`・`#id`・属性セレクタ（`[a]`、`[a=v]`、`~=` `|=` `^=` `$=` `*=`、`i` フラグ）・子孫／`>`／`+`／`~` の結合子・カンマ区切り・[構造擬似クラス](reference-ja.md#4-css-セレクタ)・`:not()` で、未対応の構文（`:hover` など）は例外になる。スタイルシートも同じセレクタエンジンを使う。スクリプトが有効なときは `<noscript>` の中身に加えて、その中のスタイルシートも読み込まない（Issue #115）。Issue #115 で、`element.dataset`、`new Image()`（読み込みを行わない切り離された `<img>`）、`window.name`（空文字列）を追加し、`document.querySelector("html")` がルート要素に一致するようにし、パーサが見つけた script のヘッドノードに `id` / `data-*` 属性を残すようにした。制約: `dom.Node` は属性を map で持つので属性の順序を保持しない。列挙 API（`attributes`、`getAttributeNames`）は順序が不定になるため提供しない。Issue #77: ライブラリが window / document の存在を調べても失敗しないよう、`window.self` / `top` / `parent`、`document.defaultView`、`node.ownerDocument`、およびレイアウトのスタブ（`offsetLeft` / `offsetTop` は 0。`getBoundingClientRect`・`offsetWidth` / `offsetHeight`・`clientWidth` / `clientHeight` は現在はブロック要素・フォーム部品・画像を実測し、そのほかの要素では 0。`pageXOffset` / `scrollY` は 0、`innerWidth` / `innerHeight` は 1024 / 768）を用意した。同じく Issue #77 で、`setInterval` / `clearInterval`、`parentNode` / `insertBefore`、`document.currentScript`（パーサが見つけた script は `<head>` にノードを持ち、`src` は元の絶対 URL）、`screen`、`URL` / `URLSearchParams`（読み取りのみ）、`nodeName` / `nodeType`、`document.characterSet`、`Window` / `HTMLDocument` の `toStringTag` も追加した。ローダは CSS `url()` 内の `%23…`（エンコードされた `#fragment`）を取得対象から外すので、SVG の data URI から失敗ダウンロードが出なくなった
- DOM の書き換え API と再レイアウト（J-3）: 要素に `textContent` の setter、`setAttribute` / `removeAttribute`、`appendChild` / `removeChild` / `remove`、`document.createElement` / `createTextNode` が付いた。`innerHTML` は未対応。スクリプトはスタイル計算とレイアウトの前に実行されるため、書き換えはまとめて1回のレイアウトに反映される。読み込みは ParseFile（パースとスクリプト実行）と Renderer（フォントセットを一度だけ構築し、パース済み文書を何度でもレイアウトできる）に分けた。スクロール位置とフォーム入力はレイアウトの外（ビューアの状態、ノードを鍵にするフォーム状態）にあるため、再レイアウトでも保持される
- イベントとタイマー（J-4）: `setTimeout` / `clearTimeout`、`setInterval` / `clearInterval`、および要素と `document` の `addEventListener` / `removeEventListener`（対応する type は `click` と `submit`）。イベントオブジェクトは `type`、`target`、`currentTarget`、`preventDefault()`、`defaultPrevented`、`stopPropagation()` を持ち、イベントは対象から祖先をたどって `document` まで伝播する（キャプチャ段階はない）。goja はスレッドセーフではないため、JS のランタイムはページの生存期間だけ生き、専用の goroutine（イベントループ）が所有する。初期スクリプト・タイマーのコールバック・リスナーはすべてジョブとしてそこで1つずつ実行され、ジョブごとに J-1 と同じ上限（5秒、メモリ監視）がかかる。ループは時刻の取得と待ちを小さな clock インターフェース越しに行うので、テストでは偽の時計でタイマーを進められる。ホストは `scripting.Session`（`Run`、`DispatchClick`、`DispatchSubmit`、再描画通知用の `SetOnJobDone`、`Close`）を通してループとやり取りし、`giobackend.ParseFile` が Session を作って `Parsed.Session` と `Document.Session` から辿れるようにする。ページ遷移では Session を `Close` する必要があり、これでループが止まり、待機中のタイマーはすべて破棄される。未対応: `fetch`。ジョブはループの goroutine 上で DOM を書き換えるため、ホストのレイアウトは `Session.Sync`（レイアウトをジョブとしてループ上で実行する）を通す。ビューアは再描画通知が合体して失われても変更を取りこぼさないよう、終わったジョブの数（`JobsDone`）が動いたら再レイアウトする。ログやジョブ完了のコールバックから Session へ呼び戻すのは安全で、ループの goroutine 上では待たずにその場で実行される

- ツールバーとアドレスバー（Issue #53）: 画面上部に「←」（戻る）・URL 入力欄・「≡」（ポップアップメニュー）の帯を表示する。URL 欄は通常の Editor ウィジェットで、Enter で入力先へ移動する（`example.com` のようなホスト名には https:// を補い、文書の拡張子で終わる裸の名前はローカルファイルとして扱う）。メニューの中身は「戻る」「再読み込み」「URLをコピー」。ウィンドウのタイトルにはページの `<title>` を表示する（無ければ場所そのもの）。ページ一覧は帯の高さだけ下にずらして描き、select のドロップダウンの座標計算にもその分を加えている

- ブラウザは連続レイアウトを使います（Issue #54）。CSS で指定された強制改ページも無効にし、表の見出しは一度だけ描画します。スクロール範囲には、フレームのボックスや描画のない余白も含めます。空の文書と frameset は A4 の高さを維持します。

- `location`（Issue #56）: スクリプトから `location`（`window.location`・`document.location` からも同じもの）と `document.URL` が使える。値は netload が書き換えたローカルファイルではなく、ページの本来の URL（`giobackend.ParseFileAt` が渡す。ローカルファイルではその `file:` URL）。`href`、`protocol`、`host`、`hostname`、`port`、`pathname`、`search`、`hash`、`origin`、`toString()` は URL Standard の直列化に従う（既定ポートは省き、`file:` の origin は `null`）。スクリプトからのページ遷移に対応した（Issue #123）: `href` への代入と `assign()`・`replace()`・`reload()` は `Session.SetOnNavigate` 経由でホストへ通知され、ビューアが実際に遷移する（`replace` と `reload` は履歴エントリを置き換える）。断片だけの変更は同一文書内遷移としてセッション内で処理する。同一文書内遷移はビューアの履歴とも同期する（Issue #132）: 断片変更・`history.pushState` / `replaceState`・JS からの traversal は `Session.SetOnSameDocNavigate` でホストへ通知され、ビューアは履歴エントリ（文書インスタンス番号 `Doc` と断片を持つ）・URL バー・断片位置へのスクロールへ反映する。ビューアの「戻る／進む」（Alt+Left / Alt+Right、メニューにも「進む」を追加）は、隣のエントリが同一文書内なら `Session.TraverseHistory` でセッション側をたどり、文書をまたぐ場合のみ通常の読み込みを行う。文書をまたいで再読み込みしたページでは JS 側の履歴はその文書の先頭から始まるため、同一文書内の残りの移動は読み込みで処理される

- ウィンドウの余白（Issue #58）: ページ領域の四方に 8dp の余白を空け、内容がウィンドウの端にくっつかないようにした（外側のグレー背景が枠に見える）。ページの拡大率は余白を引いた幅で計算し、select のドロップダウンのウィンドウ座標にも同じ余白を加えている

- スクリプトからの表示・非表示（Issue #66）: CSS の `display: none` / `block` 自体は対応済みだった（style 属性、スタイルシート、`setAttribute("style", ...)` のいずれでも隠れる）が、スクリプトが実際に使う2つの API が無く、ハンバーガーメニューが切り替わらなかった。要素に `el.style`（camelCase の名前付きプロパティ、`getPropertyValue` / `setProperty` / `removeProperty`、`cssText`、`length`、`item()`）と `el.classList`（`add` / `remove` / `toggle` / `contains`、`length`、`item()`）、それに `el.className` を追加した。どちらも style / class 属性が実体なので、書き込みは通常の DOM 変更として次のレイアウトに反映され、ボタンのクリックでメニューを開閉できる

- Web Storage（Issue #62）: スクリプトから `localStorage` と `sessionStorage` が使える。`getItem` / `setItem` / `removeItem` / `clear` / `key` / `length` に加え、名前付きプロパティ（`localStorage.name`、`Object.keys`）にも対応し、同名のキーを保存してもメソッドが優先される。領域はオリジンごとで挿入順を保ち、上限は 5MiB（超える保存は QuotaExceededError を投げる）。データは `internal/webstorage` が持ち、local はクッキーと同じ場所の `localstorage.json` へ永続化（デバウンス付きの原子的書き込み、0600。`ASAGAO_STORAGE_FILE` で場所を変更可）、session はプロセス内（タブセッション）にだけ残る。オリジンの決め方は `location` と同じで、タプルオリジンはその直列化、`file:` ページは1つのバケットを共有し、`about:blank` は独立

- `navigator` と `XMLHttpRequest`（Issue #71・#72）: グローバルに読み取り専用の `navigator`（`userAgent`・`appName`・`appCodeName`・`appVersion`・`product`・`platform`・`language`・`languages`・`onLine`・`cookieEnabled`・`hardwareConcurrency`・`maxTouchPoints`・`webdriver`・`doNotTrack`・`javaEnabled()`・`sendBeacon()`）と `XMLHttpRequest`（`open` / `send` / `abort` / `setRequestHeader` / `getResponseHeader` / `getAllResponseHeaders` / `overrideMimeType`、状態定数、`responseText` / `response`（`""`・`"text"`・`"json"`）/ `status` / `statusText` / `responseURL`、`timeout`、`onreadystatechange` 等のイベントハンドラと `addEventListener` / `removeEventListener`）を追加した。`navigator.userAgent` は `netload` と同じ文字列を共有する。`XMLHttpRequest` は http/https のみを許可し（`file:` 等は拒否）、非同期リクエストは裏の goroutine で通信して結果をイベントループのジョブとして返す（ページ遷移で Session を閉じると進行中の通信もキャンセルされる）。ビューアは共有 HTTP クライアント（クッキーとキャッシュ付き）を Session にも渡している

- `performance`: グローバルに読み取り専用の `performance`（`window.performance` からも同じもの）を追加した。`now()` と `timeOrigin` に加え、User Timing API（`mark` / `measure` / `clearMarks` / `clearMeasures` / `getEntries` / `getEntriesByType` / `getEntriesByName`）と、既存の計測スクリプト向けの `timing` / `navigation` プロパティを提供する

- Web Crypto の基本セット（Issue #80）: `crypto.getRandomValues`（整数型の型付き配列のみ、65,536 バイト超は QuotaExceededError）、`crypto.randomUUID`、`crypto.subtle.digest`（SHA-1/256/384/512、Promise で ArrayBuffer を返す。データは手元にあるため計算は同期だが、Promise の reaction は通常どおり現在のスクリプトの後に流れる）。subtle の残り（暗号化・署名・鍵管理）は未実装
- SVG 画像（Issue #88）: `<img>` と背景画像の SVG を、width/height/viewBox からサイズを決めて oksvg/rasterx でラスタライズし（`internal/svgimg`）、ビューア・PNG 出力・PDF 出力とも既存のラスタ画像と同じ経路で描く（ビューアは表示サイズの2倍でラスタライズし、拡大してもぼやけないようにする）。また、ビューアに SVG や PNG/JPEG/GIF のファイル・URL を直接指定したときも、最小限の HTML に包んで同じ経路で画像として表示する。HTML に直接書く `<svg>` 要素は DOM から SVG 文字列に書き戻して同じ経路で描く。フィルタ・マスク・アニメーション、`<text>`（ラスタライザへフォントを渡していないため）は未対応
- innerHTML と fetch（Issue #92）: `innerHTML` の取得と設定に対応した。設定は要素の文脈でフラグメントとしてパースし（`dom.ParseFragment`、table なら tbody が補われる）、接続済み要素では挿入されたスクリプトを実行し、挿入された `<style>` は文書のシートとして登録する（再設定しても登録済みシートは取り消されない）。`fetch` はセッションの HTTP スタックでリクエストし、Response（status、ok、Set-Cookie を除くヘッダ、1回だけ読める text / json / arrayBuffer）で Promise を解決する。Issue が挙げていた `setInterval` と `XMLHttpRequest` は実装済みだった。scripting.go のコメントに setInterval が未対応と残っていたのもあわせて直した
- UI の言語がロケールに追随する: ビューア自身の文言（ポップアップメニューの項目と、保存結果のウィンドウタイトル）は、ja ロケールなら日本語、それ以外のロケールが設定されていれば英語になる。起動時に LANGUAGE / LC_ALL / LC_MESSAGES / LANG から決める（`internal/viewer/locale.go`）。Windows では環境変数が未設定か、選択されたロケールが C または POSIX の場合、取得できれば Windows の表示言語を使う。環境変数が未設定で表示言語も取得できない場合、ビューアは日本語を使う。通常は LC_ALL / LC_MESSAGES / LANG を参照する `navigator.language` と `navigator.languages` にも、同じ Windows のフォールバックを適用する
- Flexbox（Issue #98）: `display: flex` / `inline-flex` はブロックレベルの flex コンテナとしてレイアウトされる（`internal/layout/flex.go`）。row・row-reverse・column・column-reverse 方向、wrap（row 方向）、gap、flex-grow/shrink/basis（どのアイテムも min-content サイズを下回らない。column ではコンテナの高さが確定している場合に高さへ作用する）、justify-content、align-items/align-self（stretch 含む）、余りを吸収する auto マージンに対応。アイテムは block 化され（float は仕様どおり無効）、それぞれが独立した BFC になり、flex ラインは表の行と同じくページ分割の1単位。Issue #83 の「flex コンテナ内で float が落ちる」問題も解消し、kujirahand.com/wiki でフロートしたクジラの SVG の横にテキストが回り込む（重ならない）ことを確認した。未対応: `order`、`align-content`、column 方向の折り返し、正確な baseline 揃え、`inline-flex` の atomic なインラインボックス扱い
- `@media` と `var()`（Issue #99）: メディアクエリはパース時に評価される（`internal/css/media.go`）。環境は PDF/PNG が print＋ページ内容幅、ビューアが screen、フレーム文書はレイアウト種別による。`width` 系と `orientation`、範囲構文 `(400px <= width <= 800px)` に対応し、不明な特徴は決して一致しない。`media` 属性も評価する。カスタムプロパティ（`internal/css/vars.go`）は継承され、参照同士も解決でき、循環は無効化される。`var()` は宣言の適用前に置換され、置換に失敗した宣言は捨てられる。`:root` に対応し、カスケードは文書要素（html）から始まるようになった

- Seleniumによる自動操作（Issue #287、14節）: `gao run` の Selenium 風ドライバ API と、`gao serve` の W3C WebDriver サブセット（Python / Node.js の Selenium クライアントから操作可能）で、Webアプリのテストを自動化できる

Issue #2 の計画（P0〜J-5）は完了しました。

バイナリの大きさは、ネットワーク対応の時点で 17.4MB（strip 後 12.4MB、gzip 後 5.1MB）でした。

## 16. どのモデルが何をしたか ― 委任の記録

このプロジェクト自体が「AI モデルへ仕事を委任する実験」でもあるので、誰が何をしたかも記録の一部です。実行ごとのトークン数は残していないため、表には作業ごとに実装とレビューを担ったモデルを書きます。手元にある数値として、PR #31 の Codex Sol レビューは 13,353 トークン、PR #32・#35・#34 の合同 Sol レビューは 30,013 トークンでした。

| 作業 | 実装 | レビュー |
|---|---|---|
| IME 検証、ベクター描画、ネットワーク対応（土台） | Muse | ネットワーク対応の PR は agy（Gemini 4 Neon）。条件を直してからマージ |
| エンジンの `<hr>` 対応 | Codex Terra（下書き）を Muse が補正 | agy（Gemini 4 Neon） |
| 計画の小 Issue への分割（4節） | ― | Claude Opus |
| P0-1 リクエスト基盤（PR #23） | Claude Code Sonnet | Muse（検証とミューテーションテスト） |
| P0-2 ナビゲーションモデル（PR #24） | Claude Code Sonnet | Codex Terra（指摘なし） |
| C-1 クッキーの jar（PR #25） | Claude Code Sonnet | Muse（検証） |
| C-2 クッキーの永続化（PR #26） | Claude Code Sonnet | Codex Terra（指摘3件を全件修正） |
| F-1 フォーム描画（PR #27） | Claude Code Sonnet | Codex Sol（条件付き可→修正） |
| F-2 Page.Controls（PR #28） | Claude Code Sonnet | Codex Sol（条件付き可→修正） |
| F-3 送信の組み立て（PR #29） | Claude Code Sonnet | Codex Sol（1度「不可」。Issue 本文自体の誤りも直してマージ） |
| 本書（PR #30） | Muse | Codex Sol（表現を事実に合わせて修正） |
| F-4 ビューアのテキスト入力（PR #31） | Claude Code Sonnet | Codex Sol（条件付き可。必須条件の「ラベル除去を描画元ノードの一致にする」を実装） |
| F-5 checkbox / radio（PR #32） | Claude Code Sonnet | Codex Sol（条件付き可。entry list の radio グループ正規化を追加） |
| F-6 select のドロップダウン（PR #35） | Claude Code Sonnet | Codex Sol（必須の修正なし） |
| 本書のこの記録自体（PR #34） | Muse | Codex Sol（条件付き可。上の説明文を表の実態に合わせた） |
| F-7 送信の実行と遷移（PR #37） | Claude Code Sonnet | レビュー待ち |
| F-8 multipart/form-data（PR #40） | Claude Code Sonnet | GitHub Copilot（中1件: Content-Type のヘッダー注入。裏取りして修正） |
| K-1 キャッシュ方針の純粋関数（PR #41） | Claude Code Sonnet | レビュー待ち |
| K-2〜K-4 のキャッシュ設計 | Claude Opus（設計のみ） | — |
| K-2 ディスクキャッシュストア（PR #42） | Claude Code Sonnet | Muse（検証、ミューテーションテスト） |
| K-3 キャッシュトランスポート（PR #42） | Claude Code Sonnet | Muse（検証、ミューテーションテスト） |
| K-4 キャッシュの組み込み（PR #42） | Claude Code Sonnet | Muse（検証、ミューテーションテスト） |
| J-1 スクリプト実行と console（PR #45） | Claude Code Sonnet | Muse（検証、ミューテーションテスト） |
| J-2 DOM 読み取り API（PR #46） | Claude Code Sonnet | Muse（検証、ミューテーションテスト） |
| J-3 DOM 書き換え API と再レイアウト（PR #47） | Claude Code Sonnet | Muse（検証、ミューテーションテスト） |
| J-4 イベントとタイマー（PR #48） | Claude Code Sonnet（Session とイベントループ）、Muse（ビューア配線） | — |
| J-5 JavaScript ビルドのサイズ計測（PR #49） | Muse（計測と README への記録） | — |
| ツールバーとアドレスバー（Issue #53、PR #55） | Muse | — |
| ページ分割の廃止（Issue #54、PR #59） | Muse（初版）、クジラさんがエンジン側の Continuous 方式に作り替え | — |
| ウィンドウの余白（Issue #58、PR #65） | Muse | — |
| 表示切り替えのための el.style と el.classList（Issue #66、PR #68） | Muse | — |
| Web Storage: localStorage / sessionStorage（Issue #62、PR #63） | Muse | — |
| J-0 scripting の境界と asagao_js タグ（PR #43） | Claude Code Sonnet | Muse（検証） |

通して、Muse（全体を進めるエージェント）が委任の指示書を書き、結果の検証（テスト、ミューテーションテスト、コードの読み直し、ヘッドレス X サーバーでの画面確認）、実装者やレビュアーの誤りの修正、マージと記録を担いました。形になった分担は、実装は Sonnet、重いレビューは Sol、手早いレビューは Terra、計画は Opus。そしてレビュアーの言うままに直すことはせず、指摘は必ず裏取りしてから反映する、という進め方です。

| ウィンドウ余白をページ背景色で塗る | Muse 本体 | 設計・実装・テスト（canvas 色の伝播規則、ピクセル実測） |
| DOM API の不足分（getElementsByTagName / HTMLScriptElement / 動的 script / window イベント） | Muse 本体 | 設計・実装・テスト（ミューテーション3件、実機で load と動的読込を確認） |
| 要素の querySelector / querySelectorAll（Issue #78） | Muse 本体 | 実装・テスト（スコープのミューテーション確認） |
| Web Crypto 基本セット（Issue #80） | Muse 本体 | 実装・テスト（乱数・ダイジェストのミューテーション確認） |
| SVG 画像の表示（Issue #88） | Muse 本体 | 実装・テスト（ミューテーション確認）、実機で Wiki のクジラ SVG を確認 |
| innerHTML / fetch の実装（Issue #92） | Muse 本体 | 実装・テスト（ミューテーション確認） |
| メニューのロケール切替（日英） | Muse 本体 | 実装・テスト（ミューテーション確認）、両ロケールを実機で確認 |
| Flexbox レイアウト（Issue #98） | Muse 本体（計画は Claude Opus） | CSS プロパティ、row/wrap/justify/align、column、ページ分割単位、テスト（ミューテーション確認）、Wiki ページで実地確認 |
| `@media` と `var()`（Issue #99） | Muse 本体（計画は Claude Opus） | クエリ評価と環境配線、カスタムプロパティと置換、範囲構文、`:root` と html 起点のカスケード、テスト（ミューテーション確認） |

## 17. 有名サイト10選の壁 ― AIブラウザは簡単には作れなかった（2026-12-05の記録）

Issue #2 の計画を終え、Selenium まで作ったところで、目標を「日本の有名なWebサイトに問題なくアクセスできること」に置き直した（Issue #346）。基準は、表示できる（真っ白・クラッシュにならない）、レイアウトが大きく崩れない、スクロールできる、リンクをクリックして遷移できる、画像が表示できる、の5点である。ところが、10サイトを1つずつ実際に開いて確認してみると、結果は厳しかった。

開発者（クジラさん）の言葉をそのまま残す。

> こんなに苦労しているのに、日本の有名サイトがほとんど表示不可か要修正なんて！やばい！AIブラウザ簡単には作れない！ということが分かっただけでも

そのとおりで、この時点の集計は表示OKが1件だけ、残り9件は要修正か表示不可だった。有名サイトは、長年のブラウザ互換の積み重ね、大量のJavaScript、ボット対策の上に成り立っている。自前のレイアウトエンジンと自前のJS実行系でそこへ挑むと、足りないものが1サイトごとに違う形で現れる。楽天市場では jQuery が必要とするDOM APIの不足を何件も潰してようやく土台に立ち、NHKニュースでは本文以前に403で取得自体ができず、Amazon.co.jp ではボット対策で中身のない応答が返った。「AIに作らせればブラウザくらいできる」という見立てが崩れたこと自体が、この実験で得た一番はっきりした知見である。ブラウザは簡単には作れない。ただし、表示できない理由は1件ずつ具体的に名前が付くようになった。それが次の改善の入口になる。

### Issue #346 のスナップショット（2026-12-05時点）

Issue #346 本文の基準サイト一覧を、この時点の記録としてそのまま写す（状態はIssue本文の表記どおり。集計: 表示OK 1件／要修正 5件／表示不可 4件）。

| # | サイト名 | URL | 状態（2026-12-05時点） |
|---:|---|---|---|
| 1 | Wikipedia 日本語版 | https://ja.wikipedia.org/ | 表示OK（#351〜#354・#356 解決、#355 は不具合なし、#358 は改善課題として継続） |
| 2 | NHKニュース | https://www3.nhk.or.jp/news/ | 要修正（自宅IP経由では表示可） |
| 3 | Yahoo! JAPAN | https://www.yahoo.co.jp/ | 要修正（#372〜#374） |
| 4 | 楽天市場 | https://www.rakuten.co.jp/ | 表示不可（#404） |
| 5 | 価格.com | https://kakaku.com/ | 要修正（#380・#381） |
| 6 | 食べログ | https://tabelog.com/ | 要修正（#386・#387） |
| 7 | クックパッド | https://cookpad.com/jp | 要修正（#389・#390・#391） |
| 8 | Amazon.co.jp | https://www.amazon.co.jp/ | 表示不可（ボット対策で202空応答） |
| 9 | メルカリ | https://jp.mercari.com/ | 表示不可（#396） |
| 10 | pixiv | https://www.pixiv.net/ | 表示不可（#397） |

進め方はIssue #346 のとおりで、1サイトずつ実際に開いて確認し、問題は原因ごとに別Issueへ切り出してこのIssueからリンクする。全10サイトが表示OKになったら、この目標は達成とする。

## 18. Yahoo!ニュースの記事が消えるまで ― スクリプト互換の5つの壁（2026-12-08の記録）

改善の優先順位をIssue #533 で決め直した。第1優先はレイアウトの土台、第2優先は「スクリプトが途中で死なず、最後まで走ること」、第3優先は小さな欠落APIである。第2優先の中心になったのが、Yahoo!ニュースの記事ページだった（Issue #496）。ページ自体は描画されるのに、見出しと本文が無く、スケルトンのような表示になる。

調査の最初の収穫は、前提が誤っていたことだった。「本文はサーバー側レンダリング（SSR）の時点でスケルトンなのではないか」という見立ては外れで、SSR の HTML には見出しも本文も全文入っていた。記事は、表示された後に消えていたのである。そこで、SSR の HTML とスクリプト一式をローカルに写したミラーで決定的に再現できるようにし、React のバンドルにログを埋め込んで、ハイドレーション（SSR の DOM を React が引き継ぐ処理）の不一致エラー #418 がどこで出るかを追った。不一致は最初13件あった。潰していくと、その背後に独立したバグが5つ重なっていることが分かった。

1つ目は、非同期ジェネレータである。JSエンジンの Sobek は `async function*` をコンパイルできず、それを含むスクリプト全体が SyntaxError で落ちていた。メルカリでは本体のチャンク3本が全滅し、フッターだけが描画されていた（Issue #396）。Sobek の更新では直らないことが分かったため、コンパイルがこのエラーで失敗したときだけ、定義を「空の非同期イテレータを返す通常関数」に変換して再試行する劣化フォールバックを入れた（PR #536）。データは空になるが、スクリプト全体が死ぬよりはましである。

2つ目は、メモリ上限の発火の仕方である。上限256MiBは絶対値で判定していたが、Yahoo のページはGC後も260〜269MiBを保持するのが正常なワーキングセットで、コールバックのたびに上限へ当たって残りのスクリプトが打ち切られていた。初期スクリプトは絶対値のまま、タイマーや MutationObserver などのコールバック系ジョブは「開始時点のヒープ＋256MiB」の増加分で判定し、歯止めとして絶対天井（上限の4倍）も残す形に変えた（PR #537）。

3つ目は、DOM の小さな未実装と、noscript の扱いである。`Node.nodeValue` と `CharacterData.data` が未実装で、テキストノードの照合が軒並み失敗していた。さらに、スクリプト実行前に `<noscript>` のサブツリーを DOM の木から削除していたが、ブラウザではスクリプト有効時でも noscript 要素自体は木に残る。この2件を直すと不一致は13件から1件まで減った（PR #545）。

4つ目は、script 要素の配置である。アサガオは `<script>` を DOM の木に入れず別に収集し、実行時に全スクリプトのノードを `<head>` の下へ合成配置していた。つまり、本文中にある script の `parentNode` が全部 HEAD になっていた。残り1件の不一致は、独立したルートの唯一の子がインライン script という箇所で、その照合が「対応するノードが無い」で失敗していたものだった。パーサが記録した本来の親と直前の兄弟の位置へ配置するように変え、不一致（#418）と回復エラー（#423）は0件になった（PR #553）。

ここでもう1つ、前提が覆った。「#423 の回復処理（クライアント側の再描画）で記事が戻らない」という見立ては誤りで、#423 は別のルートのエラーであり、その再描画自体は成功していた。記事の削除はそれとは独立した問題として、Issue #548 に切り出した。

5つ目は、フレームワークの例外処理に捕捉される小さな例外である。記事モジュールは Error Boundary（例外を捕まえて、その部分を丸ごと消す仕組み）で包まれていた。その境界が捕まえていたのは RangeError で、出所は記事のリアクション件数を整形する `(340).toLocaleString("ja-JP")` だった。Sobek では `Number.prototype.toLocaleString` が `toString` と同じ実装への別名登録になっていて、第1引数を基数（radix）と誤解釈し、例外を投げていたのである。反証として、先頭で `toLocaleString` をブラウザ相当の実装に差し替えると、記事が見出し・本文ごと残ることを確認した。セッション初期化でブラウザ準拠の実装に上書きし、同種の別名登録だった BigInt 版も一緒に直した（PR #559）。さらにライブのページでは、未実装の `getComputedStyle` が TypeError になって同じ境界に捕捉される第2の壁も残っていたため、カスケード計算に裏付けられた読み取り専用の computed style を実装した（Issue #525、PR #561）。なお、候補に挙がっていた「パーサがコメントノードを落とす件」と「noscript の中身の解釈差」は、実測でどちらも原因ではないと否定できた。ついでに、Yahoo のピックアップページの XHR ハンドラが呼ぶ `document.createEvent` の未実装も判明し、実装した（Issue #556、PR #560）。

結果として、最新 main（cd6021b）で Yahoo の記事ページをライブで4回開き、4回とも見出しと本文が表示され、不一致・RangeError・getComputedStyle の TypeError・メモリ上限のエラーは全回0件だった。NHK はエラー0件、メルカリも非同期ジェネレータのエラーは0件である。

教訓は単純である。「有名サイトが出ない」理由は、大抵は派手な未実装ではなく、組み込みメソッドの別名登録のような小さな仕様差だった。そして、その小さな例外がフレームワークの例外処理に捕捉されると、部品1つではなく画面ごと消える形で現れる。ブラウザ互換では「例外を投げないこと」そのものが、表示の前提条件になる。
