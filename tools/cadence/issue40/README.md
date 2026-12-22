# Issue 40 の実機試験

Windows 11 amd64、Go 1.27.5、Python 3.15.3。NucBoxG3 Plus の Intel N150（4 コア）、Intel Graphics 32.0.101.5813、使用可能な物理メモリ総量 7.75 GiB、Windows 11 Pro 10.0.26100、バランス電源、1920×1080・60 Hz を使用した。個人用設定とインストール済みアプリは試験対象外。入力が 180 秒以上なく、他の再生・検証がないときだけ実行する。画面にテスト用ウィンドウを開くため、専用の空いているセッションが必要。実行中のユーザー入力を検出したら現在の計測を破棄して停止する。

## 再現

新しいフォルダーの中で PowerShell を使う。アプリソースは固定し、一時的な go.mod と go test -overlay の中だけで共有版を切り替える。ログがあると完了済みの組み合わせをスキップするので、再試験ごとに新しいファイル名を選ぶ。

```powershell
$owner = 'https://github.com/sh4869221b'
git clone -q --depth 1 -b v0.3.0 "$owner/niconico-mygo-shared.git" base
git clone -q --depth 1 -b v0.1.23 "$owner/niconeon.git" n
git clone -q --depth 1 -b v0.4.24 "$owner/niconico-desktop-mygo.git" d
git clone -q --branch verify/issue-40 "$owner/niconico-mygo-shared.git" lab2
git -C lab2 checkout --detach e9b17e7cd7aec2b86c77b7ecb29d161af388f76e
git clone -q --branch verify/issue-40-scratch "$owner/niconico-mygo-shared.git" opt
git -C opt checkout --detach b74f349152cd9b74597d3160ee42142e2be158b6
git clone -q --branch verify/issue-40-shaping "$owner/niconico-mygo-shared.git" trial
git -C trial checkout --detach 2bcddd7fa54788163284504269583309020a5f3b
$env:GOWORK='off'
$env:CGO_ENABLED='0'
$env:PYTHONUTF8='1'
python lab2/tools/cadence/build40.py base
python lab2/tools/cadence/build40.py trial
python lab2/tools/cadence/build40.py opt
python lab2/tools/cadence/run40.py paired.jsonl record n 4200,256,320,15000,real,art 960,1920 1 7 base trial
python lab2/tools/cadence/run40.py opt.jsonl record n 4200,256,320,15000,real,art 960,1920 1 7 base opt
python lab2/tools/cadence/run40.py play.jsonl series nd real,4200 960,1920 2 7 base opt
python lab2/tools/cadence/run40.py play.jsonl series nd real,4200 960,1920 1 7 base opt
```

* 共有基準 6baf921fdcf255744171e8573c7c7e760b657614、Niconeon f015751605f54aa5c552ea6d164fa764d0f217d4、Desktop 0b9ed360578bf18bfbd316e36f7254becee7655a。候補の試験用ワークフローは製品に含めない。
* tools/cadence/60hd.mp4 は既存の合成映像。音量 0、1280×720、60 fps。固定コメント資料は [niconicomments の公開サンプル](https://github.com/xpadev-net/niconicomments/blob/5d209d63a8ce3766ba23e2ed4eecb2d260d08ccb/docs/sample/commentdata/0.json) 954 件を build40.py が SHA-256 確認後に使用する。本文はログに記録しない。vpos を 10 ms 単位で換算し、動画の該当区間だけを表示する。
* 合成入力は forty.go.in を参照。256 件・4,200 件は各 9 件の 1 件を上、1 件を下に固定し、1 秒で一斉に開始。320 件は 10 ms 刻み 8 群。15,000 件は 25 ms 間隔の履歴。art は 3 行の長文に全角空白と記号を含め、上・下・流れるコメントを交互に割り当てる。
* 各実行は新規プロセス。入力と反復回数により前後の順序を入れ替える。各条件で独立に集計し、各試行内の p50 は中央値、p95 と p99 は nearest rank。表にはその値をさらに試行間で中央値・最小・最大に集約する。外れ値は除かない。
* record は共有 Overlay.Draw から Recorder を 1,700 ms で初回、同時刻で停止、1,900 ms へ移動、1,500 ms へ戻り、1,700 ms へ再構築。履歴は 6→6→12→6→6 秒。後の 3 回の再構築では RebuildActive を呼ぶ。ラベル数、グリフ数、配置と座標のハッシュも保存。QPC の初回経過は Frame 呼び出しだけを計り、Go のヒープ割当、GC 回数、停止時間を併記する。GPU 提示を含まない。
* series は両アプリの実際の再生ビューをテストビルドから呼ぶ。動画を Media Foundation で開いて 750 ms 付近で速度設定。1,100〜3,800 ms 未満を集計し、一時停止、約 250 ms 後に 5.6 秒へ移動、1.45 秒へ戻り、再開後 2.95 秒まで。シーク時間は操作を開始したフレームから移動先近くの映像 PTS を含む提出まで。ネットワーク認証、サービスからの取得やログイン、通常のアプリ起動全体は含まない。
* submit は DXGI Present 復帰間の経過時間。実際に物理パネルに表示された時刻ではない。Over は厳密に 1,000/60 ms 超の割合でジッタにも反応する。above25 は 25 ms 超の割合。work はビュー構築、coord は弾幕時刻が変わったフレーム間、lag は動画時刻と弾幕時刻の絶対差 p99。skips は映像 PTS が 60 fps 換算で飛んだ数。120 枚/秒相当の 2 倍速入力を 60 Hz で描画するときも発生する。MF のカウンタが取得できない場合は欠測として扱う。
* cpu はプロセスの CPU 消費（1 コアで 100%）、gpu は非同期 D3D11 タイムスタンプ、gpuPct は対象区間の GPU 描画時間合計 / 経過時間。マシン全体やデコードエンジンの利用率ではない。transferMs と atlasTransfer はそれぞれ映像転送呼び出しとアトラス同期の CPU 側所要時間（ms）。処理区間の計測は入れ子で単純合算不可。OS やアプリを横断するトレースは収集していない。

## 計測段階

1. 公開版の予備試験には [初期の計測コード](https://github.com/sh4869221b/niconico-mygo-shared/tree/a19db5c576deb4d8c80f4ce296e03f51d01b356f/tools/cadence) を使用。上の lab2 と同じ手順で、このコミットを別フォルダーに用意する。`build40.py base` 後、`run40.py control.jsonl series nd real,off 960,1920 1,2 7 base` と `run40.py dense.jsonl series nd 4200 960,1920 2 7 base` を実行。指定した外寸に枠が含まれるためクライアントの実寸は 944×532 と 1904×1072。経過は Go の単調時計で測った。メモリはワーキングセットの観測最大値。初期値と後の実寸指定版の数値を直接比較しない。
2. `trial` は段落単位の一括計測だけ、`opt` は各段落の先頭 4 つの字形列について作業領域を再利用し、数値専用の経路を維持する候補。それぞれ公開版と交互に比較した。ビルドと record では [0082c7a](https://github.com/sh4869221b/niconico-mygo-shared/tree/0082c7af3c6859f1fe924e6a44493ec2d238f8a8/tools/cadence) を使用。上記の e9b17e7 は同じバイナリで series のウィンドウ寸法取得と 25 ms 超の集計だけを追加。両版とも再生時は 960×540 と全画面 1920×1080、Desktop の弾幕幅は周囲のペインを除いた 648 と 1556。メモリはプロセスの PeakWorkingSetSize。アプリ内の 4,200 件は先行する移動分 3,266 件から始まり、固定分が加わると 4,200 件になる。Recorder 初回は固定分も含める。
3. プロファイル専用の別プロセスで `run40.py prof.jsonl profile n 4200 960 1 1 base` を実行し、`go tool pprof -top base-n/probe40.exe base.pprof` で 10 回分を確認した。時間測定用のプロセスでは CPU プロファイラーを起動しない。区間別時間は Go の単調時計で分解した概算であり、短い処理では 0 ms に丸まることがある。各段階が重なるため合計して解釈しない。

`record` の時間は ms、割当量は bytes。`series` の start は記録開始から最初の提出まででデコード完了時刻とは異なる。first は最初のコメントの提出時刻、firstWork はそこでのビュー構築所要時間、peak は同時コメント数、pause は停止中のレイヤー更新回数。MF の rendered と dropped は区間内のカウンター差分であり、表示周期を超える入力も含む。MF は更新粒度が粗く、特に 4,200 件では 1 回の集計区間に入る提出が少ない。画面上の重複回数を表す数値ではない。

| CSV | 条件 |
|---|---|
| [control](control.csv) | 初期版で公開版の実コメント表示と非表示、1・2倍 |
| [dense](dense.csv) | 初期版で公開版の4,200件、2倍 |
| [trial](trial.csv) | Recorder で公開版と最初の候補 |
| [record](record.csv) | Recorder で公開版と作業領域再利用を含む候補 |

各行の `n` は反復回数。プレイヤー欄の n は Niconeon、d は Desktop。Recorder は n 側の試験用バイナリから共有描画コードを直接呼んだ。4,200 件、960 幅では、作業領域を再利用する候補と公開版の両方で 50,400 字形。入力・寸法・段階ごとに全試行の (Hash, Glyphs, Count) を 64 ビット整数で照合し、最初の候補と次の候補のどちらも全 60 組で一致した。

## 再生結果と追試

- [両アプリでの 224 回](play.csv) は上記の series で各 7 回。各時刻と GPU 区間は別系統で測定した。使用する映像は全試験で同じ。
- 全画面での動画ドロップ、4 秒のコメント終了境界をまたぐシーク時間を切り分けるため、集計プログラムに停止時の表示数と時刻を追加。バイナリを変更せず下記を実行した。各 9 回ずつ、実行順を先の 7 回と逆に始めた。[高密度の追試](expiry.csv) と [停止時の表示数ごとの内訳](expiry-rows.csv)、[通常再生の追試](normal.csv) は元の 7 回と分けた。

```powershell
git -C lab2 checkout --detach 223da0221ba856bbba70c8aa4b4d947a91c1509b
python lab2/tools/cadence/run40.py expiry.jsonl series nd 4200 1920 2 9 opt base
python lab2/tools/cadence/run40.py normal.jsonl series nd real 1920 1,2 9 opt base
```

既存の計測フックなしのベンチマークも比較した。[v0.3.0](base-bench.txt) と [候補](opt-bench.txt) で順序を交互にし、各 7 プロセス、各 3 回。再現時は各ツリーで次を実行する。

```powershell
go test -c -mod=readonly -o bench.exe ./danmaku
.\bench.exe '-test.run=^$' '-test.bench=^BenchmarkOverlayPaths$/^4200$/^(First|Seek|Paused)$' '-test.benchtime=3x' '-test.benchmem'
```

初回 222.86（220.62～226.90）→154.84（147.41～164.37）ms、戻り 2.52→2.49 ms、停止中 2.26→2.37 ms。停止・戻りの割当回数はそれぞれ 0 回・10 回のまま。通常の 1 倍・2 倍で全画面の 7 回と 9 回を合わせる場合は、各試行内の値を 16 個並べて中央値を計算する。

## 公開後の最終確認

同じ NUCBOX で改めて [Niconeon v0.1.24](https://github.com/sh4869221b/niconeon/tree/1d5e81e07d02baba7d438e680730c97758a2d825) と [Desktop v0.4.25](https://github.com/sh4869221b/niconico-desktop-mygo/tree/46ee1d501751908627a47a37a63cafa25c633b6f) のソースを取得。新しい一時ディレクトリでモジュールを取得し直し、共有 v0.3.1 のチェックサムと replace がないことを照合した。go mod vendor を使って同じ共有ソースのコピーに試験用の計測を適用した。配布 ZIP そのものの確認は [別の Windows 環境での起動・更新・新規インストール試験](https://github.com/sh4869221b/niconico-mygo-shared/actions/runs/51008205112) を参照。

```powershell
$owner = 'https://github.com/sh4869221b'
git clone -q --depth 1 -b v0.1.24 "$owner/niconeon.git" n
git clone -q --depth 1 -b v0.4.25 "$owner/niconico-desktop-mygo.git" d
git clone -q --branch verify/issue-40 "$owner/niconico-mygo-shared.git" lab2
$env:PYTHONUTF8='1'
python lab2/tools/cadence/confirm.py
python lab2/tools/cadence/run40.py final.jsonl series nd real,4200 960 2 1 final
```

[各 1 回の最終確認](final.csv)。全 4 回が停止・前後シーク・再開の最終段階 5 に到達した。これらの数値は性能比較の 7 回や追試の 9 回には含めていない。
