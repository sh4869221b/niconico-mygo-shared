param(
    [Parameter(Mandatory)] [ValidateSet('d','n')] [string]$Player,
    [Parameter(Mandatory)] [string]$Root,
    [switch]$BuildOnly
)
$ErrorActionPreference = 'Stop'
$env:CGO_ENABLED = '0'
$env:GOWORK = 'off'
$env:PYTHONUTF8 = '1'
$env:GOTOOLCHAIN = 'local'
$repo = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$taskRoot = Join-Path $Root ("overlay-" + [guid]::NewGuid())
New-Item -ItemType Directory $taskRoot | Out-Null
$specs = @{
 n = @('niconeon','ffc568c07a713a057daae49c52e141012ec384fa','e2bd189b1a75311b2d3179ee9449990565f8a324')
 d = @('niconico-desktop-mygo','1f1b1e4d72c795d4678b0d911ee548e30379ce50','bf81672d6aec1fecf57043c5667fb6e767d6a964')
}
$item = $specs[$Player]
$hashes = @('3f6c8ad907fa44a4c30a2ec309d323a321186021','bb5ac30345a72fbc25dd57929969702a17a2a65a')
$versions = @('v0.2.7','v0.2.8-0.20261221083810-bb5ac30345a7')
$source = Join-Path $taskRoot $item[0]
git clone --no-checkout "https://github.com/sh4869221b/$($item[0]).git" $source
if ($LASTEXITCODE) {throw 'Could not stage app'}
$players = @()
foreach ($i in @(0,1)) {
    $local = Join-Path $taskRoot "app-$i"
    $lib = Join-Path $taskRoot "shared-$i"
    $temp = Join-Path $taskRoot "probe-$i"
    git -C $source worktree add --detach $local $item[$i+1]
    if ($LASTEXITCODE -or (git -C $local rev-parse HEAD) -ne $item[$i+1]) {throw 'App changed'}
    git clone -q --no-checkout --no-hardlinks $repo $lib
    if ($LASTEXITCODE) {throw 'Cannot stage library'}
    git -C $lib checkout --detach $hashes[$i]
    if ($LASTEXITCODE -or (git -C $lib rev-parse HEAD) -ne $hashes[$i]) {throw 'Library changed'}
    python "$PSScriptRoot/cycle.py" $Player $local $lib $temp
    if ($LASTEXITCODE) {throw 'Trace setup failed'}
    Push-Location $local
    try {
        $module = 'github.com/sh4869221b/niconico-mygo-shared'
        if ((go list -mod=readonly -m $module) -ne "$module $($versions[$i])") {throw 'Module mismatch'}
        $modfile = Join-Path $temp player.mod
        Copy-Item go.mod $modfile
        Copy-Item go.sum (Join-Path $temp player.sum)
        go mod edit "-modfile=$modfile" "-replace=$module=$lib"
        if ($LASTEXITCODE) {throw 'Cannot configure test build'}
        $flags = @()
        if ($Player -eq 'n') {$flags += '-tags=mygo_noinspector'}
        $exe = Join-Path $temp releasePlayerProbe.exe
        go test -c -mod=readonly "-modfile=$modfile" -buildvcs=false -overlay "$temp/overlay.json" @flags -o $exe .
        if ($LASTEXITCODE) {throw 'Timing build failed'}
        if ((git status --porcelain)) {throw 'Unexpected consumer change'}
        $players += $exe
        Get-FileHash $exe | Format-List
    } finally {Pop-Location}
}
if (!$BuildOnly) {
    $env:CYCLE_REPORT = Join-Path $taskRoot 'results'
    python "$PSScriptRoot/compare-cycle.py" $Player @players
    if ($LASTEXITCODE) {throw 'Inspect playback evidence'}
}
