# Installs or updates GlossPop on Windows for the current user, without
# administrator rights and without the SmartScreen warning.
#
# GlossPop.exe is not code-signed. Windows marks files downloaded in a browser
# with the "Mark of the Web", and SmartScreen then warns on the first start
# ("Windows protected your PC"). This script checks the SHA-256, copies
# GlossPop.exe to %LOCALAPPDATA%\Programs\GlossPop, removes the mark
# (Unblock-File), adds a Start menu entry and starts the app. The folder
# belongs to the user, so the in-app updater can replace GlossPop.exe later.
#
# Usage (PowerShell):
#   powershell -ExecutionPolicy Bypass -File install-windows.ps1 [-Exe FILE.exe]
#   irm https://github.com/mykytaserdiuk/glosspop/releases/latest/download/install-windows.ps1 | iex
# Without -Exe the script takes the newest GlossPop-*-windows-amd64.exe next to
# itself or in Downloads, otherwise it downloads the newest release (public
# repository only).
# Options: -Version 0.2.0 (download that release), -NoStart.
# Env:     GLOSSPOP_REPO (default mykytaserdiuk/glosspop)
#
# The file stays ASCII: Windows PowerShell 5.1 reads scripts without BOM (and
# text from irm) in the ANSI code page, so umlauts are built from [char].

param(
  [string]$Exe = "",
  [string]$Version = "",
  [switch]$NoStart
)

$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue" # Invoke-WebRequest is slow with it
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$ae = [char]0x00E4; $ue = [char]0x00FC; $dash = [char]0x2013

$repo = if ($env:GLOSSPOP_REPO) { $env:GLOSSPOP_REPO } else { "mykytaserdiuk/glosspop" }
$appName = "GlossPop"
$installDir = Join-Path $env:LOCALAPPDATA "Programs\$appName"
$target = Join-Path $installDir "$appName.exe"

function Say([string]$msg) { Write-Host "==> $msg" }
# throw, not exit: with irm | iex, exit would close the PowerShell window.
function Die([string]$msg) { throw "Fehler: $msg" }

function Get-Sha256([string]$path) {
  (Get-FileHash -Algorithm SHA256 -LiteralPath $path).Hash.ToLowerInvariant()
}

# Finds the newest GlossPop-*-windows-amd64.exe in the given folders.
function Find-Exe([string[]]$dirs) {
  $found = foreach ($d in $dirs) {
    if ($d -and (Test-Path -LiteralPath $d)) {
      Get-ChildItem -LiteralPath $d -Filter "$appName-*-windows-amd64.exe" -File -ErrorAction SilentlyContinue
    }
  }
  $found | Sort-Object LastWriteTime -Descending | Select-Object -First 1
}

$work = $null
try {
  if (-not $Exe -and -not $Version) {
    $downloads = Join-Path $env:USERPROFILE "Downloads"
    $local = Find-Exe @($PSScriptRoot, $downloads)
    if ($local) { $Exe = $local.FullName }
  }

  if ($Exe) {
    if (-not (Test-Path -LiteralPath $Exe)) { Die "Datei nicht gefunden: $Exe" }
    $Exe = (Resolve-Path -LiteralPath $Exe).Path
    Say "Installiere $(Split-Path -Leaf $Exe)"
    $shaFile = "$Exe.sha256"
    if (Test-Path -LiteralPath $shaFile) {
      $want = ((Get-Content -LiteralPath $shaFile -Raw).Trim() -split "\s+")[0].ToLowerInvariant()
      if ((Get-Sha256 $Exe) -ne $want) {
        Die "Pr$($ue)fsumme von $(Split-Path -Leaf $Exe) stimmt nicht mit $(Split-Path -Leaf $shaFile) $($ue)berein."
      }
      Say "Pr$($ue)fsumme stimmt"
    } else {
      Write-Host "    Keine .sha256-Datei neben $(Split-Path -Leaf $Exe), Pr$($ue)fsumme nicht gepr$($ue)ft."
    }
  } else {
    # Download: update.json names the file and its SHA-256.
    $base = if ($Version) { "https://github.com/$repo/releases/download/v$($Version.TrimStart('v'))" } else { "https://github.com/$repo/releases/latest/download" }
    Say "Lade $base/update.json"
    try {
      $feed = Invoke-RestMethod -Uri "$base/update.json" -UseBasicParsing
    } catch {
      Die "Release nicht gefunden ($base). Ist das Repository privat? Dann die .exe im Browser herunterladen und mit -Exe angeben."
    }
    $entry = $feed.archives.'windows-amd64'
    if (-not $entry) { Die "Das Release $($feed.version) enth$($ae)lt keine Windows-Version." }
    $work = Join-Path ([IO.Path]::GetTempPath()) ("glosspop-install-" + [Guid]::NewGuid())
    New-Item -ItemType Directory -Path $work | Out-Null
    $Exe = Join-Path $work "$appName.exe"
    Say "Lade $appName $($feed.version)"
    Invoke-WebRequest -Uri $entry.url -OutFile $Exe -UseBasicParsing
    if ((Get-Sha256 $Exe) -ne $entry.sha256) { Die "Pr$($ue)fsumme der heruntergeladenen Datei stimmt nicht." }
    Say "Pr$($ue)fsumme stimmt"
  }

  # GlossPop shows its windows through Microsoft Edge WebView2 (part of
  # Windows 11; on Windows 10 usually installed together with Edge).
  $webview = @(
    "HKLM:\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}",
    "HKLM:\SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}",
    "HKCU:\Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"
  ) | Where-Object { (Test-Path $_) -and (Get-ItemProperty -Path $_ -Name pv -ErrorAction SilentlyContinue).pv }
  if (-not $webview) {
    Write-Host "    Hinweis: Die Microsoft Edge WebView2 Runtime scheint zu fehlen. Download:" -ForegroundColor Yellow
    Write-Host "    https://developer.microsoft.com/microsoft-edge/webview2/" -ForegroundColor Yellow
  }

  $running = Get-Process -Name $appName -ErrorAction SilentlyContinue
  if ($running) {
    Say "Beende laufendes $appName"
    $running | Stop-Process -Force
    $running | Wait-Process -Timeout 10 -ErrorAction SilentlyContinue
  }

  Say "Kopiere nach $installDir"
  New-Item -ItemType Directory -Force -Path $installDir | Out-Null
  Copy-Item -LiteralPath $Exe -Destination $target -Force
  Unblock-File -LiteralPath $target
  # Leftover of an in-app update (internal/updater).
  Remove-Item -LiteralPath (Join-Path $installDir ".$appName.exe.old") -Force -ErrorAction SilentlyContinue

  $startMenu = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs"
  $shell = New-Object -ComObject WScript.Shell
  $link = $shell.CreateShortcut((Join-Path $startMenu "$appName.lnk"))
  $link.TargetPath = $target
  $link.WorkingDirectory = $installDir
  $link.Description = "$appName $dash Vokabelkarten"
  $link.Save()
  Say "Startmen$($ue)-Eintrag angelegt"

  # Autostart ("Beim Anmelden starten") points to the exe it was turned on
  # from, e.g. in Downloads; move it to the installed copy.
  $run = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Run"
  if ((Get-ItemProperty -Path $run -Name $appName -ErrorAction SilentlyContinue).$appName) {
    Set-ItemProperty -Path $run -Name $appName -Value "`"$target`""
    Say "Autostart zeigt auf die installierte Version"
  }

  if (-not $NoStart) {
    Start-Process -FilePath $target -WorkingDirectory $installDir
    Say "$appName l$($ae)uft: Symbol im Infobereich der Taskleiste (falls versteckt, $($ue)ber den Pfeil ^ einblenden)"
  }
} finally {
  if ($work) { Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue }
}
