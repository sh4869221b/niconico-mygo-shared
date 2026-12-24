# 出典と第三者ライセンス

## 共有処理

同一所有者の次の 2 プロジェクトから、依頼に基づいて共通部分を移しました。各アプリのルートにはアプリ全体を対象とするライセンスの記載はありません。このリポジトリでも、下記の第三者ライセンスをアプリ固有のコードや共有処理に一律に適用していません。

* [Niconeon v0.1.13](https://github.com/sh4869221b/niconeon/tree/3d405f4c1cf9226c0233454af3f46c87087225c5)（main と同一）
* [Niconico Desktop MyGo #220 反映後](https://github.com/sh4869221b/niconico-desktop-mygo/tree/e1c7fcf0a47072d45cbb71ab6aa7cb7101f62dac)（v0.4.19 からの変更は先頭映像の復旧）

| 移行先 | 利用したコードと範囲 |
| --- | --- |
| bounded, commenttext | 両者で一致した bounded_read.go と internal/commenttext/text.go、およびテスト。ベンチマークは Desktop 版 |
| comment | native_comment_decode.go, native_comment_tokens.go のブロック読み取り、トークン解析、整形、安定ソート。通信・投稿者情報の変換・保存可否の判断は除外 |
| danmaku | native_danmaku.go と Desktop の native_display.go のコマンド、フォント、表示時刻・順序、表示枠と文字計測。配置・描画・先読みの状態管理は除外 |
| playback | playback.go と native_player.go の時刻表示、動画の表示範囲 |
| density | comment_density.go と native_heatmap.go の区間計算と集計。対象の絞り込み、列数、終端の扱い、再集計のタイミング、描画はアプリ側で指定 |

弾幕の配置、移動索引、表示時刻による再構築、文字領域の判定は [Niconeon #64](https://github.com/sh4869221b/niconeon/pull/64) を含む [38a76fd](https://github.com/sh4869221b/niconeon/tree/38a76fd37357abae4e95446a06390d18de5e9518) から移しました。一括描画、レイアウトの保持、先読みと起動時の計測結果の取り込みには [Desktop #210](https://github.com/sh4869221b/niconico-desktop-mygo/pull/210) を含む [7c44393](https://github.com/sh4869221b/niconico-desktop-mygo/tree/7c4439375764c7b8bd52715c82dfe5b71f164574) の処理と検証用データを使用しました。

## MyGo

[MyGo v0.11.1](https://github.com/egoist/mygo/tree/a6b1443931c10e6308c5fec726ec9544ee54bba5) を基に [Desktop で改修したソース](https://github.com/sh4869221b/niconico-desktop-mygo/tree/e1c7fcf0a47072d45cbb71ab6aa7cb7101f62dac/dependencies/mygo) を利用しています。Copyright (c) 2026 MyGo contributors、[MIT ライセンス本文](mygo/LICENSE)。Desktop v0.4.19 時点の Git tree `fe092b3e7ccaacb41f988add71c026b75ba0c33d` から #220 の先頭フレーム再読み込み修正を取り込んだ `af9b08c80cb5e5f33319166aaf3b56739bba7386` です。

`mygo/` に取り込んだのは上記ツリーの実装、組み込みデータ、テスト（動画 2 点を含む）、ライセンスの計 774 ファイルです。Go ファイル中のパッケージパスを本モジュールに合わせて置換しています。元の go.mod、開発ツール・リポジトリ設定と説明文書の計 10 ファイルは除外しています。対象の一覧と移植手順は [tools/import-mygo.py](tools/import-mygo.py) にあります。テスト動画はアプリの実行ファイルに組み込まれません。

共有版の [Windows 用の再生速度パッチ](tools/windows-rate.patch) は `ui/video/mf_windows.go` と `ui/video/mf_rate_windows_test.go` の 2 ファイルに適用します。再生速度の変更後に ARM64 で時刻と映像が停止する問題と、一時停止からの再開時に選択した速度が失われる問題を対象としています。

続いて [バッファリング状態の修正](tools/windows-buffering.patch) を同じ `ui/video/mf_windows.go` に適用します。映像が再び進んでも再バッファ中の表示が残る場合に対応します。再開通知が届かない場合は、映像転送時の再生準備状態と後続の転送時の時刻の進行を確認して待機を解除します。共有版の回帰テスト `ui/video/mf_buffering_windows_test.go` を 1 ファイル追加し、合計 775 ファイルです。

[ラベル描画の修正](tools/label-scratch.patch) は `internal/text/label.go` と `internal/text/label_test.go` に適用します。空白など、塗りと縁取りのどちらにも画素がない文字が描画用の作業領域を消費しないようにします。

[長いラベルの描画の修正](tools/long-label.patch) は `ui/runtime.go`、`ui/text_label.go`、`ui/text_label_test.go` に適用します。長いラベルがある場合に限り、最大 255 字形分の作業領域をビューごとに確保して再利用します。

[重なったラベルの描画の修正](tools/repeated-label.patch) は `ui/text_label.go`、`ui/text_label_test.go` に適用します。同一の描画命令内で位置や色などが一致する場合に限り、中央揃えの文字列の字形をコピーします。個々の塗りと縁取りは元の順序で重ねます。

[GPU 描画用の配列の確保方法の変更](tools/instance-capacity.patch) は `internal/gpu/gpu.go` と `internal/gpu/glyph_test.go` に適用します。字形が少しずつ増えるときに限り、配列の拡張時に直前の容量の 4 分の 1 と 2,048 要素の小さいほうを上限に余裕を持たせます。初回の見積もりと描画順は変わりません。

[文字画像の再配置の変更](tools/atlas-growth.patch) は `internal/scene/atlas.go`、`internal/scene/atlas_test.go`、`internal/text/raster.go` に適用します。文字画像を格納する領域の拡大と再配置が重なる場合に、必要な画像を新しい位置へ直接コピーします。拡大後の寸法、画像の配置、描画に使うテクスチャの更新通知は従来どおりです。

[重なった移動コメントの描画の変更](tools/scrolling-label.patch) は `ui/text_label.go` と `ui/text_label_test.go` に適用します。同じ横座標に同じレイアウトが集中したときも、同じ描画命令内で縦座標・色・縁取り・透明度などが一致した字形を描画順に再利用します。

[字形検索の変更](tools/label-key.patch) は `internal/text/label.go` と `internal/text/label_test.go` に適用します。拡大率と縁取り幅は同じ行の中で、文字の濃淡に関する設定は同じフォントが続く間だけ再利用します。字形番号と小数位置は文字ごとに照合します。

## ビルドに関連する通知

[third_party/](third_party/) の本文は Niconeon v0.1.13 の同名ファイルです。アプリの配布時は使用したツールチェーンとモジュールのバージョンに合わせて同梱してください。

| 対象 | ファイル |
| --- | --- |
| MyGo (MIT) | mygo-LICENSE |
| Go (BSD-3-Clause) | go-LICENSE, go-PATENTS |
| github.com/ebitengine/purego v0.11.3 (Apache-2.0) | purego-LICENSE |
| github.com/go-text/typesetting v0.3.5 (Unlicense OR BSD-3-Clause) | go-text-typesetting-LICENSE |
| golang.org/x/image v0.48.0, x/net v0.65.0, x/text v0.45.0 (BSD-3-Clause) | golang-x-*-LICENSE, golang-x-*-PATENTS |
| [Unicode データ](https://www.unicode.org/license.txt) | Unicode-LICENSE |
| [Public Suffix List](https://github.com/publicsuffix/list/blob/d6c92f1bbb7433e5db7b8405c25d4035fb8ff376/public_suffix_list.dat)（x/net/publicsuffix の生成元、MPL-2.0） | public-suffix-list-LICENSE |

[文字画像の再配置前の処理の変更](tools/label-retry.patch) は `internal/text/label.go` と `internal/text/label_test.go` に適用します。最初の描画ですでに領域不足が判明した字形は、同じ描画中だけ通常の描画処理と同様に空として扱います。最初の割り当てと再描画時は従来どおり処理します。

[Windows の文字画像の更新処理](tools/d3d11-atlas.patch) は `internal/gpu/d3d11/d3d11.go` と `internal/scene/atlas.go` に適用し、`internal/gpu/d3d11/atlas_windows_test.go` を追加します。D3D11 の描画元が切り替わるときと再配置時には画像全体を転送し、サイズが同じならテクスチャを再利用します。

[サブピクセル文字の部分再描画](tools/subpixel-damage.patch) は `internal/scene/damage.go` に適用し、`internal/raster/damage_test.go` を追加します。文字の再描画が必要かどうかを、その文字が参照する画像の更新範囲で判定します。

[文字の再描画範囲を調べる処理の変更](tools/glyph-damage.patch) は `internal/scene/damage.go` と `internal/scene/transform.go` に適用し、`internal/scene/damage_test.go` を追加します。字形の境界と変形の有無を一度の走査で確認します。

[固定字幕を含む描画内容の比較の変更](tools/stable-glyphs.patch) は `internal/scene/damage.go` と `internal/scene/damage_test.go` に適用します。描画命令の数が同じときは各命令を一度だけ比較し、変化のない字形のコピーと画像の更新範囲の計算を減らします。

[Windows の短いラベルの計測](tools/label-burst.patch) は `internal/text/dwrite_windows.go` の複数行の作業領域を変更し、`internal/text/burst_windows.go`、`internal/text/burst_windows_test.go`、`ui/burst_windows.go` を追加します。同時に表示される短い文字列を段落に分けて一括計測し、通常のレイアウトキャッシュに挿入します。MyGo の採用コミットに変更はありません。

[弾幕ラベルの字形検索](tools/label-placement.patch) は `internal/text/label.go`、`internal/text/raster.go`、`internal/text/label_test.go`、`internal/text/stroke_atlas_test.go` に適用します。同じフォントが続く間は小数位置の刻みと描画設定を再利用し、文字ごとに位置を求めて縁取りと塗りの組を照合します。フォントが切り替わるときは設定を取り直します。移植元とライセンスは従来どおりです。
