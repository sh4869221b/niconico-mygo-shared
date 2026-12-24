# Disposable checkouts only. Nothing is pushed; never run inside a developer's checkout.
$ErrorActionPreference = 'Stop'
$env:GOWORK = 'off'
$env:CGO_ENABLED = '0'
if (!$env:GITHUB_ACTIONS -or !$env:GITHUB_WORKSPACE) { throw 'Run only in disposable GitHub Actions workspace' }
$root = $env:GITHUB_WORKSPACE
$out = Join-Path $root comparison
New-Item -ItemType Directory -Path $out | Out-Null
$shared = 'github.com/sh4869221b/niconico-mygo-shared'
function Replace-Exact([string]$Text, [string]$Before, [string]$After) {
    if (!$Text.Contains($Before)) { throw 'Consumer source changed; inspect candidate adapter' }
    return $Text.Replace($Before, $After)
}
function Run-Tests([string]$Mode, [string]$Tags, [string]$Label) {
    go test -mod=readonly -tags $Tags -count=1 -v -run 'Test(Thumbnail|CatalogThumbnail|FilePanelThumbnail|PublicComments|CommentsFailClosed|CommentsReadLimits|LargeCommentDecode|NativeCommentRequest|DanmakuFrameSequence|WindowsDanmakuFrames|NativePlayerPlaybackRateControl)' . |
        Tee-Object -FilePath (Join-Path $out "$Label-$Mode-tests.txt")
    if ($LASTEXITCODE) { throw "Tests failed for $Label $Mode" }
    go test -mod=readonly -tags $Tags -run '^$' -bench '^BenchmarkDanmakuFrame$/^Moving$' -benchtime=128x -count=3 -benchmem . |
        Tee-Object -FilePath (Join-Path $out "$Label-$Mode-2x-bench.txt")
    if ($LASTEXITCODE) { throw "Benchmark failed for $Label $Mode" }
    if (!(Select-String -Path (Join-Path $out "$Label-$Mode-2x-bench.txt") -Pattern '^BenchmarkDanmakuFrame/Moving')) {
        throw 'Benchmark did not match'
    }
}
Push-Location $root
try {
    (git -C shared rev-parse HEAD) | Set-Content (Join-Path $out 'shared-commit.txt')
    foreach ($label in 'niconeon','desktop') {
        Push-Location (Join-Path $root $label)
        try {
            git rev-parse HEAD | Set-Content (Join-Path $out "$label-commit.txt")
            go mod download
            if ($LASTEXITCODE) { throw 'Pinned module download failed' }
            go list -m $shared | Set-Content (Join-Path $out "$label-pin.txt")
            $tags = if ($label -eq 'niconeon') { 'mygo_noinspector,mygo_danmaku_render' } else { 'mygo_danmaku_render' }
            # Both applications use this same synthetic input and step. Double the
            # media clock increment, not the 60Hz renderer frame cadence.
            $bench = Get-Content -Raw native_danmaku_bench_test.go
            $bench = Replace-Exact $bench 'int64(i%512)*1000/60' 'int64(i%512)*2000/60'
            [IO.File]::WriteAllText((Resolve-Path native_danmaku_bench_test.go), $bench)
            Run-Tests 'pinned' $tags $label

            # Apply the precise production call-site adaptation in the checkout;
            # same transport, URL rules, user cache and cancellation before/after.
            $text = (Get-Content -Raw thumbnail.go).Replace("`r`n", "`n")
            $text = Replace-Exact $text "`t`"bytes`"`n" ''
            $text = Replace-Exact $text "`t`"image`"`n" ''
            $text = Replace-Exact $text "`t`"github.com/sh4869221b/niconico-mygo-shared/bounded`"`n" "`t`"github.com/sh4869221b/niconico-mygo-shared/bounded`"`n`t`"github.com/sh4869221b/niconico-mygo-shared/thumbnail`"`n"
            if ($label -eq 'niconeon') {
                $before = @'
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (kind != "jpeg" && kind != "png" && kind != "webp") ||
		cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 2048 || cfg.Height > 2048 || cfg.Width*cfg.Height > 2<<20 {
'@
                $after = @'
	limits := thumbnail.Limits{MaxDimension: 2048, MaxPixels: 2 << 20, Formats: []string{"jpeg", "png", "webp"}}
	if !limits.Validate(data) {
'@
            } else {
                $before = @'
	info, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || ctx.Err() != nil || info.Width <= 0 || info.Height <= 0 ||
		info.Width > thumbnailMaxDimension || info.Height > thumbnailMaxDimension {
'@
                $after = @'
	limits := thumbnail.Limits{MaxDimension: thumbnailMaxDimension}
	if !limits.Validate(data) || ctx.Err() != nil {
'@
            }
            $text = Replace-Exact $text ($before.Replace("`r`n", "`n")) ($after.Replace("`r`n", "`n"))
            [IO.File]::WriteAllText((Resolve-Path thumbnail.go), $text)
            go mod edit "-replace=$shared=../shared"
            if ($LASTEXITCODE) { throw 'Temporary replace failed' }
            go mod tidy
            if ($LASTEXITCODE) { throw 'Candidate module resolution failed' }
            Run-Tests 'candidate' $tags $label
            go build -mod=readonly -tags $tags -o (Join-Path $out "$label-candidate.exe") .
            if ($LASTEXITCODE) { throw 'Consumer candidate build failed' }
            # Do not publish a consumer build with a local replace.
            Remove-Item (Join-Path $out "$label-candidate.exe")
            git diff -- thumbnail.go | Set-Content (Join-Path $out "$label-adapter.patch")
        } finally { Pop-Location }
    }
} finally { Pop-Location }
