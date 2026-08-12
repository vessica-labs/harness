$ErrorActionPreference = "Stop"

$HarnessVersion = "0.2.0"
$ReleaseRoot = "https://github.com/vessica-labs/harness/releases/download/v$HarnessVersion"
$InstallRoot = Join-Path $env:LOCALAPPDATA "VessicaHarness\$HarnessVersion"
$HarnessBin = Join-Path $InstallRoot "harness.exe"

if (Test-Path $HarnessBin) {
    Write-Output $HarnessBin
    exit 0
}

switch ($env:PROCESSOR_ARCHITECTURE) {
    "AMD64" { $HarnessArch = "amd64" }
    "ARM64" { $HarnessArch = "arm64" }
    default { throw "Unsupported Windows architecture: $env:PROCESSOR_ARCHITECTURE" }
}

$Archive = "harness_${HarnessVersion}_windows_${HarnessArch}.zip"
$Temporary = Join-Path ([System.IO.Path]::GetTempPath()) ("vessica-harness-" + [System.Guid]::NewGuid())
New-Item -ItemType Directory -Path $Temporary | Out-Null

try {
    $ArchivePath = Join-Path $Temporary $Archive
    $ChecksumsPath = Join-Path $Temporary "checksums.txt"
    Invoke-WebRequest -Uri "$ReleaseRoot/$Archive" -OutFile $ArchivePath
    Invoke-WebRequest -Uri "$ReleaseRoot/checksums.txt" -OutFile $ChecksumsPath
    $ExpectedLine = Get-Content $ChecksumsPath | Where-Object { $_ -match "\s+$([regex]::Escape($Archive))$" } | Select-Object -First 1
    if (-not $ExpectedLine) { throw "Release checksum does not contain $Archive" }
    $Expected = ($ExpectedLine -split "\s+")[0].ToLowerInvariant()
    $Actual = (Get-FileHash -Algorithm SHA256 $ArchivePath).Hash.ToLowerInvariant()
    if ($Actual -ne $Expected) { throw "Checksum verification failed for $Archive" }
    Expand-Archive -Path $ArchivePath -DestinationPath $Temporary -Force
    New-Item -ItemType Directory -Force -Path $InstallRoot | Out-Null
    Copy-Item -Path (Join-Path $Temporary "harness.exe") -Destination $HarnessBin -Force
    Write-Output $HarnessBin
}
finally {
    Remove-Item -Recurse -Force $Temporary -ErrorAction SilentlyContinue
}
