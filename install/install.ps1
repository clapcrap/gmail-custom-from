# Custom Domain Sender for Gmail - helper registration script.
# Places the helper exe in %LOCALAPPDATA%\GmailCustomFrom and registers it
# as a Chrome Native Messaging host under HKCU (no admin rights needed).
param(
    [string]$ExtensionId = "lchimdjhkmhojhgimhccmijfehokjjjn"
)

$ErrorActionPreference = "Stop"
$HostName = "com.gmailcustomfrom.smtp_helper"
$InstallDir = Join-Path $env:LOCALAPPDATA "GmailCustomFrom"
$ExeName = "gmail-custom-from-helper.exe"

# --- Localization -------------------------------------------------------
# Display strings come from lang/<code>.lang next to this script (or in
# the extension folder / install folder). Japanese Windows UI -> ja-JP,
# anything else -> en-US. Missing keys fall back to en-US, then the key.
$script:LangCode = if ((Get-UICulture).Name -like "ja*") { "ja-JP" } else { "en-US" }
$script:LangDirs = @(
    (Join-Path $PSScriptRoot "lang"),
    (Join-Path (Split-Path $PSScriptRoot -Parent) "lang"),
    (Join-Path $PSScriptRoot "extension\lang"),
    (Join-Path $env:LOCALAPPDATA "GmailCustomFrom\lang")
)

function Read-LangFile([string]$Code) {
    foreach ($dir in $script:LangDirs) {
        $path = Join-Path $dir "$Code.lang"
        if (Test-Path $path) {
            $dict = @{}
            foreach ($line in (Get-Content -Path $path -Encoding UTF8)) {
                $trimmed = $line.Trim()
                if ($trimmed -eq "" -or $trimmed.StartsWith("#")) { continue }
                $eq = $line.IndexOf("=")
                if ($eq -lt 0) { continue }
                $key = $line.Substring(0, $eq).Trim()
                if ($key -eq "") { continue }
                $value = $line.Substring($eq + 1).Trim()
                $sb = New-Object System.Text.StringBuilder
                for ($i = 0; $i -lt $value.Length; $i++) {
                    $handled = $false
                    if ($value[$i] -eq "\" -and $i + 1 -lt $value.Length) {
                        $next = $value[$i + 1]
                        if ($next -eq "n") { [void]$sb.Append("`n"); $handled = $true }
                        elseif ($next -eq "r") { [void]$sb.Append("`r"); $handled = $true }
                        elseif ($next -eq "t") { [void]$sb.Append("`t"); $handled = $true }
                        elseif ($next -eq "\") { [void]$sb.Append("\"); $handled = $true }
                        if ($handled) { $i++ }
                    }
                    if (-not $handled) { [void]$sb.Append($value[$i]) }
                }
                $dict[$key] = $sb.ToString()
            }
            return $dict
        }
    }
    return @{}
}

$script:LangDict = Read-LangFile $script:LangCode
$script:LangFallback = if ($script:LangCode -eq "en-US") { $script:LangDict } else { Read-LangFile "en-US" }

function T([string]$Key) {
    $template = $script:LangDict[$Key]
    if ($null -eq $template) { $template = $script:LangFallback[$Key] }
    if ($null -eq $template) { $template = $Key }
    for ($i = 0; $i -lt $args.Count; $i++) {
        $template = $template.Replace("{$i}", [string]$args[$i])
    }
    return $template
}
# --- End localization ---------------------------------------------------

# Locate the helper exe (extracted-ZIP layout and helper-folder layout).
$src = $null
foreach ($cand in @(
    (Join-Path $PSScriptRoot "helper\$ExeName"),
    (Join-Path $PSScriptRoot $ExeName),
    (Join-Path (Split-Path $PSScriptRoot -Parent) "helper\$ExeName")
)) {
    if (Test-Path $cand) { $src = $cand; break }
}
if (-not $src) {
    Write-Host (T "install.exeNotFound" $ExeName) -ForegroundColor Red
    exit 1
}

New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
$dst = Join-Path $InstallDir $ExeName
Copy-Item $src $dst -Force
Write-Host (T "install.placed" $dst)

# Place the .lang files next to the helper so its messages can be
# localized (and new languages added) without rebuilding. The helper
# also has ja-JP/en-US embedded as a fallback.
foreach ($dir in $script:LangDirs) {
    if ((Test-Path $dir) -and ($dir -ne (Join-Path $InstallDir "lang"))) {
        $langDst = Join-Path $InstallDir "lang"
        New-Item -ItemType Directory -Force -Path $langDst | Out-Null
        Copy-Item (Join-Path $dir "*.lang") $langDst -Force
        Write-Host (T "install.langPlaced" $langDst)
        break
    }
}

# Generate the host manifest.
$manifest = [ordered]@{
    name            = $HostName
    description     = "Gmail Custom From SMTP helper"
    path            = $dst
    type            = "stdio"
    allowed_origins = @("chrome-extension://$ExtensionId/")
}
$manifestPath = Join-Path $InstallDir "$HostName.json"
$json = $manifest | ConvertTo-Json
[System.IO.File]::WriteAllText($manifestPath, $json, (New-Object System.Text.UTF8Encoding($false)))
Write-Host (T "install.manifestCreated" $manifestPath)

# Register in HKCU (no admin rights needed).
$regPath = "HKCU:\Software\Google\Chrome\NativeMessagingHosts\$HostName"
New-Item -Path $regPath -Force | Out-Null
Set-ItemProperty -Path $regPath -Name "(default)" -Value $manifestPath
Write-Host (T "install.registered" $regPath)

# Smoke check.
& $dst version

Write-Host ""
Write-Host (T "install.done") -ForegroundColor Green
