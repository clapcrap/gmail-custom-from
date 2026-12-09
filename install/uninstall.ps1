# Custom Domain Sender for Gmail - helper unregistration script.
param(
    [switch]$KeepCredentials
)

$ErrorActionPreference = "Continue"
$HostName = "com.gmailcustomfrom.smtp_helper"
$InstallDir = Join-Path $env:LOCALAPPDATA "GmailCustomFrom"
$ExePath = Join-Path $InstallDir "gmail-custom-from-helper.exe"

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

# Delete saved passwords (Windows Credential Manager).
if (-not $KeepCredentials -and (Test-Path $ExePath)) {
    $env:GCF_LANG = $script:LangCode
    & $ExePath purge-credentials
    Write-Host (T "uninstall.purged")
}

# Remove the registry entry.
$regPath = "HKCU:\Software\Google\Chrome\NativeMessagingHosts\$HostName"
if (Test-Path $regPath) {
    Remove-Item -Path $regPath -Recurse -Force
    Write-Host (T "uninstall.registryRemoved")
}

# Remove installed files.
if (Test-Path $InstallDir) {
    Remove-Item -Path $InstallDir -Recurse -Force
    Write-Host (T "uninstall.helperRemoved" $InstallDir)
}

Write-Host ""
Write-Host (T "uninstall.done") -ForegroundColor Green
