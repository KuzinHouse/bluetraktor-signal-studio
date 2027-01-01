param([ValidateRange(1024,65535)][int]$Port=8749)
$ErrorActionPreference='Stop'
$binary=Join-Path $PSScriptRoot 'SignalStudio-UA-Panel.exe'
if (!(Test-Path -LiteralPath $binary)) { $binary=Join-Path $PSScriptRoot '../SignalStudio-UA-Panel.exe' }
$url="http://127.0.0.1:$Port"
$oldGC=$env:GOGC
$oldProcs=$env:GOMAXPROCS
try {
    $env:GOMAXPROCS='6'
    $env:GOGC='400'
    $panel=Start-Process -FilePath $binary -ArgumentList '--port',$Port -WindowStyle Hidden -PassThru
    $panel.PriorityClass='AboveNormal'
    Start-Sleep -Milliseconds 800
    if ($panel.HasExited){throw "Could not start panel on $Port"}
    Write-Output "Signal Studio  $url   PID $($panel.Id)"
} finally {
    $env:GOMAXPROCS=$oldProcs
    $env:GOGC=$oldGC
}
