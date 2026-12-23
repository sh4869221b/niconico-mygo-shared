# 連続描画・開始時・再利用の独立試験

専用の空いた Windows 環境で、既存のアプリや設定を使わずに実行する。Go 1.27.5 と Python 3、Git。作業フォルダー内に共有 v0.3.1 を base、比較対象の共有を opt、Niconeon v0.1.24 を n0、#143 適用後を n1、#142 候補を n、Desktop v0.4.25 を d、この検証ブランチを lab として別々に用意する。ソースを直接編集せず、テスト用の go.mod と Go overlay で各組み合わせをビルドする。計測用の変更を配布しない。

```powershell
$env:GOWORK='off'
$env:GOTOOLCHAIN='local'
$env:PYTHONUTF8='1'
python -B lab/tools/cadence/build44.py base n n0 base
python -B lab/tools/cadence/build44.py only n n1 opt
python -B lab/tools/cadence/build44.py opt n n opt
python -B lab/tools/cadence/build44.py base d d base
python -B lab/tools/cadence/build44.py opt d d opt
python -B lab/tools/cadence/run44.py opening.jsonl n 256,4200 2 3 only opt
python -B lab/tools/cadence/run44.py paired.jsonl n low44,mix44 1,2 3 base opt
python -B lab/tools/cadence/run44.py desktop.jsonl d low44,mix44 2 3 base opt
python -B lab/tools/cadence/run44.py verify.jsonl n fixed44 2 1 opt-check
python -B lab/tools/cadence/run44.py fixed.jsonl n fixed44 2 3 opt opt-fixed
python -B lab/tools/cadence/run44.py motion.jsonl n scroll44 2 3 opt-cpu:60 opt-gpu:60 opt-cpu:120 opt-gpu:120 opt-cpu:200 opt-gpu:200
python -B lab/tools/cadence/summary44.py opening.jsonl paired.jsonl desktop.jsonl verify.jsonl fixed.jsonl motion.jsonl
```

* 毎回、新規の専用フォルダーで実施。入力が180秒以内にあった場合や別プレイヤーなどが動いている間は開始せず、再生中の操作で中断。APPDATA と LOCALAPPDATA は試験専用フォルダーに向ける。60hd.mp4 は無音化して再生する。試験は各アプリのプレイヤービュー、実際のメディアエンジン・D3D11 を使用。時刻、描画負荷、転送、メモリを計測する。通常の配布 ZIP での操作や光学的な画面提示を測るものではない。
* 960×540、表示は60 Hzのまま。上限60・120・200は要求設定。高リフレッシュの実測には対応機材が必要。750 ms経過後に再生速度を変更し、1,100〜3,800 msで集計。ポーズ、5,600 msへ移動、1,450 msへ戻り再開。低密度は80 msごと、高密度は4 msごと。固定混在は500件中6件ごとに1件を移動。256、4200は時刻1秒に集中させる。先頭の動画時刻0では移動行だけ先行する。
* video は最初の正の映像 PTS を伴う DXGI Present 呼び出し後の時間、firstOverlay は最初の表示リストがあるフレームの同じ時刻。firstCPU はそのフレームのビュー処理経過、build99 は再描画のみを含む同区間の処理 p99、GPU99 は取得できた非不連続の GPU タイムスタンプ差の p99、present99 は Present 復帰間隔の p99。時間は ms、CPU は1コア基準、GPU は計測対象のコマンド時間の割合。MFdrop は Media Foundation のドロップ数、未取得は欠測。各試行の値を中央値で集約。
* fixed は再利用回数。check は実際に描き直して一致を検査。gpu は VS 内で各字形の基準位置と速度から現在の位置を計算する試作。クリッピング、字形のサブピクセル判定、当たり判定用の CPU 計算を残す。全インスタンス一致時のみ動的頂点バッファ再転送を省く。bytes はこのバッファの転送量だけを数え、動画やアトラスを含まない。VS 利用と転送削減は区別する。
* 別に共有チェックアウト内から `python3 ../lab/tools/cadence/equality44.py ../opt-n/overlay.json -bench FixedReplay -benchtime 120x -count 5` でシーン命令、字形、座標、重なり順、透過、フォント、領域変更、シーク、選択対象を比較する。CPU で VS の基準点計算も照合するが、GPU のラスタライズ結果の照合は含まない。

## 実際の Niconeon の同名ファイルと操作欄の試験

実験用の追加コードはこの検証用ブランチだけに置く。対象の画面は `application.draw`。通常の動画オープンにテストが1回開いた同じ 60hd.mp4 のストリームを渡し、合成 JSON を一時動画と同名にする。自動読込、フィルター、メディアエンジン、描画とシークは実装をそのまま利用。テスト用オフライン設定でプロファイルとログインは初期化しない。

* opt は共有 v0.3.2、n1 は Niconeon 6a1bbf2cfb707d47ecb4d66f1fb28e3cd910db25、n2 は c8f734078709fa78db5fce2c1b31de3d07fb9029、n3 は 09ec67c22c0028a6f7d3da865cdbdf649ab2074c。lab はこのブランチの fb88c0054bc5e3a911f057f47d83750e3234fcdd。
* orig は通常の読込、early は読み込み開始だけを早めた対照、side は初期案、prev は初回表示が計測上限を超えた場合に別シェーパーを起動しない最終案。これらのビルド名でセットアップを選ぶ。
* OPEN_TALL=1 では 960×720 のウィンドウで実際の操作欄の出現後も動画は 960×540 を保つ。0 では 960×540 のウィンドウの中で操作欄が動画高を変えるので、寸法不一致のバッチを破棄することを確認できる。
* adopted は UI が所有権を受け取った件数。ヒット数、初回に描画した行数、物理表示数とは別。開始時間は計測用プロセス内の動画を開く前から取得。firstOverlay は表示リストに対象行がある最初の Present 復帰であり、初めて文字がパネルに見える時点の測定ではない。動画時刻が0で開始するスクロール行は右端にある。

```powershell
python -B lab/tools/cadence/build44.py orig n n1 opt
python -B lab/tools/cadence/build44.py early n n2 opt
python -B lab/tools/cadence/build44.py side n n2 opt
python -B lab/tools/cadence/build44.py prev n n3 opt
$env:OPEN_TALL='1'
python -B lab/tools/cadence/run44.py side.jsonl n 256,4200 2 3 orig side
python -B lab/tools/cadence/run44.py early.jsonl n 4200,256 2 3 side early orig
python -B lab/tools/cadence/run44.py final.jsonl n 4200,256,low44,mix44 2 3 orig prev
$env:OPEN_TALL='0'
python -B lab/tools/cadence/run44.py narrow.jsonl n 256 2 1 orig prev
python -B lab/tools/cadence/summary44.py side.jsonl early.jsonl
python -B lab/tools/cadence/summary44.py final.jsonl
python -B lab/tools/cadence/summary44.py narrow.jsonl
```
