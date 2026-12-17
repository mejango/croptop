# Run in a fresh PowerShell process. Neither extraction nor PATH edits are allowed.
$ErrorActionPreference = 'Stop'
$root = Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid())
New-Item -ItemType Directory -Path $root | Out-Null
$env:LOCALAPPDATA = $root
$env:TEMP = $root
$script:attempts = 0
function Invoke-WebRequest {
  param([string]$Uri, [string]$OutFile, [switch]$UseBasicParsing)
  if ($Uri -notmatch '^https://github.com/mejango/croptop/releases/download/v1\.2\.3/croptop_1\.2\.3_windows_(amd64|arm64)\.zip$') {
    throw 'unexpected URL'
  }
  $script:attempts++
  [IO.File]::WriteAllText($OutFile, 'archive')
}
function Expand-Archive { throw 'reached verified extraction' }
try {
  $source = Get-Content (Join-Path $PSScriptRoot '../scripts/install.ps1') -Raw
  $valid = [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes('archive'))).ToLowerInvariant()
  foreach ($pin in @('', ('0' * 64), $valid)) {
    $code = $source
    if ($pin) { $code = $code.Replace('@TAG@','v1.2.3').Replace('@windows_arm64@',$pin).Replace('@windows_amd64@',$pin) }
    $expected = if (!$pin) { 'Use the verified installer at https://crop.top/install.ps1' } elseif ($pin -eq $valid) { 'reached verified extraction' } else { 'checksum mismatch' }
    try {
      & ([scriptblock]::Create($code))
      throw 'installer ran past extraction'
    } catch {
      if ($_.Exception.Message -ne $expected) { throw }
    }
    if (Get-ChildItem $root -Filter '*.zip') { throw 'installer retained a temporary file' }
  }
  if ($script:attempts -ne 2) { throw 'unexpected download count' }
} finally {
  Remove-Item -LiteralPath $root -Recurse -Force
}
