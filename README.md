# niconico-mygo-shared

[Niconeon](https://github.com/sh4869221b/niconeon) と [Niconico Desktop MyGo](https://github.com/sh4869221b/niconico-desktop-mygo) で共通処理を提供する Go モジュールです。アカウント、履歴の保存、キャッシュの採用条件、表示領域と設定、画面操作は各アプリが管理します。

## 接続方法

弾幕配置を利用する場合は `github.com/sh4869221b/niconico-mygo-shared v0.2.0` 以降、Go 1.27.4 以上です。Go の依存モジュールの `replace` は利用側に伝わらないため、MyGo もこの単一モジュールのパッケージとして提供します。

* 旧 `github.com/egoist/mygo` の require と replace を削除します。
* Go ソースとテスト、CI、パッケージ作成時の `-X`、依存検査で同パスを `github.com/sh4869221b/niconico-mygo-shared/mygo` に置き換えます。サブパス `/ui`、`/ui/video`、`/transfer` と型名は同じです。例として製品版の指定は `-X github.com/sh4869221b/niconico-mygo-shared/mygo.production=1` です。
* `go mod tidy`、`GOWORK=off go test -mod=readonly ./...` で確認します。各アプリの配布物には MyGo の MIT ライセンスと既存の依存関係の通知を同梱します。

採用元は Desktop [e1c7fcf0](https://github.com/sh4869221b/niconico-desktop-mygo/tree/e1c7fcf0a47072d45cbb71ab6aa7cb7101f62dac/dependencies/mygo) の Git tree `af9b08c80cb5e5f33319166aaf3b56739bba7386` です。Windows ARM64 の先頭フレーム復旧を含むこのツリーは、Niconeon v0.1.13 の採用元と一致します。共有版では Windows の [再生速度の維持](tools/windows-rate.patch) と [映像再開時のバッファリング状態の更新](tools/windows-buffering.patch)、各環境での [空白が多いラベルの描画負荷軽減](tools/label-scratch.patch)、[長いラベルの作業領域の再利用](tools/long-label.patch)、[同じ位置に重なる固定コメントの字形の再利用](tools/repeated-label.patch)、[増えていく字形の描画用配列の再利用](tools/instance-capacity.patch)、[文字画像を格納する領域の拡大時のコピー削減](tools/atlas-growth.patch)、[同じ位置で重なる移動コメントの字形の再利用](tools/scrolling-label.patch)、[同じフォントが続く行での字形検索の効率化](tools/label-key.patch)、[文字画像の再配置を待つ間に重複する検索の削減](tools/label-retry.patch)、[Windows での文字画像の更新と領域の再利用](tools/d3d11-atlas.patch)、[サブピクセル文字の部分再描画の修正](tools/subpixel-damage.patch)、[文字の再描画範囲を調べる処理の効率化](tools/glyph-damage.patch)、[固定字幕が変わったときの比較回数の削減](tools/stable-glyphs.patch) を追加しています。

## パッケージと移行先

以下のパスはすべてモジュールのルートからの相対パスです。

* `commenttext` は従来の `List`, `Overlay`, `OverlayForList` を提供します。
* `bounded.Read(r io.Reader, length, limit int64) ([]byte, error)` は従来の readBounded と同様に上限超過の判定用に 1 バイト余分に読みます。
* `comment.ReadBlocks(r io.Reader, length int64) ([][]byte, error)` は `comment.ResponseLimit` (8 MiB) 超過時に失敗します。通信エラーはアプリ側で変換します。行の保持数上限は `comment.Limit` (15000) です。
* `comment.Hint(parts [][]byte) int`, `comment.Unmarshal(parts [][]byte, dst any, opts ...jsonv2.Options) error` で配列の初期容量と JSON の読み取りを共通化します。アプリのエンベロープと JSON オプションはそのまま使えます。
* `comment.ReadArray(d *jsontext.Decoder, seen *bool, mode comment.Mode, read func() error) error` の重複は `comment.ErrRepeatedArray` です。Desktop は `comment.Compatible` を使って重複時に元データを再解析し、Niconeon は `comment.Strict` を使って重複と null 配列を拒否します。ローカルファイルの読み込みでは、配列形式のエラー（`comment.ErrInvalid`、`comment.ErrRepeatedArray`）を既存のアプリ用エラーに変換し、コールバック独自のエラーは保持します。
* 応答ごとに `comment.Decoder{Mode: comment.Strict}` または `comment.Decoder{Mode: comment.Compatible}` を用意します。`decoder.ReadRow(d *jsontext.Decoder, keep bool) (comment.Row, error)` の結果は `Body string`, `VposMs int64`, `Commands []string`, `UserID string`, `ID string`, `PostedAt time.Time`, `Incomplete bool` です。UserID はその場でアプリ固有の照合に使い、行全体を保存しないでください。Strict では欠落した必須フィールドがあると Body と UserID は空になります。履歴用 ID の検証とスレッド照合は各アプリで行います。
* `comment.Normalize(body string, ms int64) string` が空の行を除外します。`comment.Sort(rows, func(r *timedComment) int64 { return r.VposMs })` で同時刻の順を維持します。
* `playback.FormatTime(d time.Duration)`, `playback.FormatDuration(d time.Duration)`, `playback.FormatMinutes(s int)` は文字列を返します。`playback.VideoBounds(r ui.Rect, w, h int) ui.Rect` は映像の表示範囲を計算します。
* `danmaku.ParseStyle(commands []string) Style` の結果は `Position` (Scroll, Top, Bottom), `Size float32`, `RGB uint32` です。`danmaku.Cues(rows, func(r *timedComment) (string, int64, []string) { return r.Body, r.VposMs, r.Commands })` は `[]danmaku.Cue` (Body, Start, End, Style, Row) を返します。Start と End はミリ秒、Row は元の添字です。
* `danmaku.Font(size float32) ui.Font`, `danmaku.Bounds(view, picture ui.Rect) ui.Rect`, `danmaku.Measure(key danmaku.MeasureKey, width, height float32, fontSize int, extent func(string, ui.Font, float32, bool) (float32, float32)) danmaku.Metrics` を提供します。MeasureKey は Body, Size, Fixed、Metrics は Width, Height, FontSize, FitWidth を持ちます。
* `density.Step(duration time.Duration, columns int) time.Duration` と `density.Count(duration, step time.Duration, end density.End, n int, at func(int) time.Duration) density.Histogram` が秒単位の区間幅と件数を求めます。Histogram は Duration, Step, Counts, Peak と Interval(i) を持ちます。Desktop は 100 列で `density.IncludeEnd`、Niconeon は表示幅で列数を決め `density.ExcludeEnd` を使います。

## 弾幕を描く

各動画に 1 つの `danmaku.Overlay` を用意し、UI スレッドで使用します。設定値は `SetFontSize` で渡します。`Cues` が返す順序と元の行番号を保ったままアプリで NG を適用し、再生中は [`DrawVideo(ctx, rect, cues, player, maxFPS, start)`](danmaku/README.md#動画に重ねる場合) に表示領域とプレイヤーを渡します。静止画や時刻指定の描画には `Draw(ctx, rect, cues, ms, start)` を使えます。起動時の事前計測がなければ `start` は nil です。

- シーク時の巻き戻しや時刻の飛びは自動検出します。明示的に再構築する場合は `RebuildActive` を呼びます。
- 同じ動画の絞り込みを変えたら `Refilter`、取得結果を入れ替えたら `InvalidateLayout` を呼びます。同じ件数でも配置の再計算が必要です。
- `Active` は描画順です。`Label.Row` は絞り込み前の元の行、`Label.Index` は絞り込み後の描画入力に対応します。投稿者の識別や操作は各アプリが担当します。

[配置・再構築の検証と計測方法](danmaku/README.md)

## 検証

Go 1.27.4 以上で、ワークスペースと cgo を無効にしてテストします。CI は Linux と Windows (x64, ARM64) で実行します。Windows では Media Foundation の動作と WebView を使わないビルドを確認し、x64 では WebView2 のテストも実行します。元の先頭フレーム復旧テストは amd64 専用のため、ARM64 ではテストファイルのビルド条件だけを `go test -overlay` で差し替えて実行します。

```sh
export CGO_ENABLED=0 GOWORK=off
go mod download
go mod verify
go mod tidy -diff
go test -mod=readonly ./...
go vet -mod=readonly ./...
```

MyGo の移植元を検証するには、Desktop の Git 履歴を含むクローンを用意して `python3 tools/import-mygo.py ../niconico-desktop-mygo` を実行します。固定したツリーにパッケージパスの置換と共有版のパッチを適用して全ファイルを照合します。新規に生成する場合のみ、mygo ディレクトリがない状態で `--create` を指定します。

Windows の `TrySetRate` は、Media Foundation が速度変更を受理してから再開用の既定速度を更新します。ARM64 では速度の値だけ変わり映像と時刻が停止する場合があるため、受理された現在速度を一度だけ再設定します。`go test -count=1 -v -run TestNativeRateAdvances ./playback` はローカル動画をデコードし、2 倍速を選んだ後に時刻が進んで赤から青へ映像が変わることを確認します。モニターへの表示間隔や音声の出力は計測しません。

[出典、移植した範囲および第三者のライセンス](NOTICES.md)

## 依存関係の更新

[Renovate](.github/renovate.json) は Go モジュール、GitHub Actions の固定 SHA と版、[CI の `setup-go` の `go-version`](.github/workflows/test.yml) を確認します。`go.mod` の `go` は利用側の最小対応版です。CI のテスト版とは分けて管理し、最小対応版の変更は両アプリへの影響を確認して判断します。

パッチと SHA の更新はまとめ、マイナー・メジャー更新は Dependency Dashboard で承認してから PR を作成します。自動マージは行いません。レビュー時には `go.mod` の差分、[依存ライセンスと版の記載](NOTICES.md)、Linux・Windows x64・Windows ARM64 のテスト結果を確認してください。
