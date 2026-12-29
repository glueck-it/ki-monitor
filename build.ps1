# Baut alle Programmdateien nach dist\. Voraussetzung: Go ab 1.26, sonst nichts.
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
go vet ./... ; if ($LASTEXITCODE) { exit 1 }
go test ./... ; if ($LASTEXITCODE) { exit 1 }
$env:CGO_ENABLED = '0'
try {
    foreach ($t in @(@('windows', 'amd64', '.exe'), @('linux', 'amd64', ''), @('linux', 'arm64', ''))) {
        $env:GOOS, $env:GOARCH = $t[0], $t[1]
        go build -trimpath -ldflags '-s -w' -o "dist/ki-monitor-$($t[0])-$($t[1])$($t[2])" .
        if ($LASTEXITCODE) { exit 1 }
    }
}
finally {
    Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED
}
# Die Programmdateien enthalten Laufzeit und Standardbibliothek von Go; deren Lizenz muss beiliegen.
Copy-Item LICENSE dist/LICENSE.txt
Copy-Item (Join-Path (go env GOROOT) LICENSE) dist/LICENSE-GO.txt
# Prüfsummen im Format von sha256sum, damit "sha256sum -c" unter Linux funktioniert.
$sums = Get-ChildItem dist/ki-monitor-* | ForEach-Object { "$((Get-FileHash $_ -Algorithm SHA256).Hash.ToLower())  $($_.Name)" }
[IO.File]::WriteAllText("$PSScriptRoot/dist/SHA256SUMS.txt", ($sums -join "`n") + "`n")
Get-ChildItem dist | Select-Object Name, @{ n = 'MB'; e = { [math]::Round($_.Length / 1MB, 1) } }
