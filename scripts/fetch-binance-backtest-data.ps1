param(
    [Parameter(Mandatory = $true)]
    [datetime]$StartDate,
    [Parameter(Mandatory = $true)]
    [datetime]$EndDate,
    [string]$Symbol = "BTCUSDT",
    [string]$OutputDirectory = ""
)

$ErrorActionPreference = "Stop"
if ($EndDate.Date -lt $StartDate.Date) {
    throw "EndDate must be on or after StartDate."
}

$RootDir = Split-Path -Parent $PSScriptRoot
if ([string]::IsNullOrWhiteSpace($OutputDirectory)) {
    $OutputDirectory = Join-Path $RootDir "data\backtest\binance"
}
$OutputDirectory = [System.IO.Path]::GetFullPath($OutputDirectory)
New-Item -ItemType Directory -Force -Path $OutputDirectory | Out-Null
$Symbol = $Symbol.ToUpperInvariant()
if ($Symbol -notmatch '^[A-Z0-9]+$') {
    throw "Symbol must contain only letters and digits."
}

for ($date = $StartDate.Date; $date -le $EndDate.Date; $date = $date.AddDays(1)) {
    $dateText = $date.ToString("yyyy-MM-dd")
    $fileName = "$Symbol-aggTrades-$dateText.zip"
    $baseUrl = "https://data.binance.vision/data/spot/daily/aggTrades/$Symbol/$fileName"
    $zipPath = Join-Path $OutputDirectory $fileName
    $checksumPath = "$zipPath.CHECKSUM"
    $zipTemp = "$zipPath.download"
    $checksumTemp = "$checksumPath.download"

    Write-Host "Downloading $Symbol aggregate trades for $dateText..."
    try {
        Invoke-WebRequest -Uri $baseUrl -OutFile $zipTemp
        Invoke-WebRequest -Uri "$baseUrl.CHECKSUM" -OutFile $checksumTemp

        $expected = (Get-Content -LiteralPath $checksumTemp -Raw).Trim().Split([char[]]" `t`r`n")[0].ToLowerInvariant()
        $actual = (Get-FileHash -LiteralPath $zipTemp -Algorithm SHA256).Hash.ToLowerInvariant()
        if ($expected -notmatch '^[0-9a-f]{64}$' -or $actual -ne $expected) {
            throw "SHA-256 verification failed for $fileName."
        }

        Move-Item -LiteralPath $zipTemp -Destination $zipPath -Force
        Move-Item -LiteralPath $checksumTemp -Destination $checksumPath -Force
        Write-Host "Verified $fileName ($actual)"
    } catch {
        Remove-Item -LiteralPath $zipTemp, $checksumTemp -Force -ErrorAction SilentlyContinue
        throw "Could not fetch and verify $fileName from Binance Vision: $($_.Exception.Message)"
    }
}

Write-Host "Verified archives are in $OutputDirectory"
