param(
    [ValidateRange(1024,65535)][int]$Port=8749,
    [ValidateRange(1000,180000)][int]$Frames=12000,
    [ValidateRange(1,8)][int]$Sessions=4,
    [string]$LogBase,
    [ValidateRange(1,16)][int]$ClientProcs=8,
    [ValidateRange(100,5000)][int]$ClientGC=2000
)
$ErrorActionPreference='Stop'
$binary=Join-Path $PSScriptRoot 'UA-Check.exe'
if (!(Test-Path -LiteralPath $binary)) {
    $binary=Join-Path $PSScriptRoot '../.tools/cycle-check.exe'
}
$state=Invoke-RestMethod "http://127.0.0.1:$Port/opcua"
if (!$state.Running -or $state.Count -ne 2117 -or $state.Period -ne 10 -or $state.Cycle.Count -ne 9){
    throw 'Expected a running OPC UA catalog with 2117 nodes, 10 ms and 9 stages.'
}
$previousLimit=$env:GOMEMLIMIT
$previousGC=$env:GOGC
$previousProcs=$env:GOMAXPROCS
try {
    $env:GOMEMLIMIT='384MiB'
    $env:GOGC="$ClientGC"
    $env:GOMAXPROCS="$ClientProcs"
    $outputOptions=@{}
    if ($LogBase) {
        foreach ($ext in '.log','.err','.json','.before.json') {
            if (Test-Path -LiteralPath ($LogBase+$ext)){throw 'Choose a new log name'}
        }
        $outputOptions.RedirectStandardOutput="$LogBase.log"
        $outputOptions.RedirectStandardError="$LogBase.err"
        $state | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath "$LogBase.before.json" -Encoding utf8
    }
    $started=[DateTime]::UtcNow
    $check=Start-Process -FilePath $binary -ArgumentList $Port,$Frames,$Sessions -NoNewWindow -PassThru @outputOptions
    if (!$check.HasExited){$check.PriorityClass='AboveNormal'}
    $check.WaitForExit()
    if ($LogBase) {
        [pscustomobject]@{start=$started.ToString('o');end=[DateTime]::UtcNow.ToString('o');clientPID=$check.Id;exitCode=$check.ExitCode;frames=$Frames;sessions=$Sessions;port=$Port;clientProcs=$ClientProcs;clientGC=$ClientGC} |
            ConvertTo-Json | Set-Content -LiteralPath "$LogBase.json" -Encoding utf8
        Get-Content -LiteralPath "$LogBase.log"
    }
    if ($check.ExitCode -ne 0){throw "OPC UA verification failed (exit $($check.ExitCode))"}
} finally {
    $env:GOMEMLIMIT=$previousLimit
    $env:GOGC=$previousGC
    $env:GOMAXPROCS=$previousProcs
}

