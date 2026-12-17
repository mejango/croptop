# Installs the latest croptop release on Windows.
#   irm https://crop.top/install.ps1 | iex
$ErrorActionPreference = "Stop"
$repo = "mejango/croptop"
$arch = if ([System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture -eq "Arm64") { "arm64" } else { "amd64" }
$tag = '@TAG@'
$expected = if ($arch -eq "arm64") { '@windows_arm64@' } else { '@windows_amd64@' }
if ($expected -cnotmatch '^[a-f0-9]{64}$') { throw "Use the verified installer at https://crop.top/install.ps1" }
$ver = $tag.TrimStart("v")
$asset = "croptop_${ver}_windows_${arch}.zip"
$dest = Join-Path $env:LOCALAPPDATA "Programs\croptop"
New-Item -ItemType Directory -Force -Path $dest | Out-Null
$tmp = Join-Path $env:TEMP "$([guid]::NewGuid()).zip"
Write-Host "downloading croptop $ver for windows/$arch"
try {
  Invoke-WebRequest -UseBasicParsing "https://github.com/$repo/releases/download/$tag/$asset" -OutFile $tmp
  $hash = (Get-FileHash $tmp -Algorithm SHA256).Hash.ToLowerInvariant()
  if ($hash -cne $expected) { throw "checksum mismatch" }
  Expand-Archive -Force $tmp $dest
} finally {
  if (Test-Path $tmp) { Remove-Item $tmp }
}
$path = [Environment]::GetEnvironmentVariable("Path", "User")
if ($path -notlike "*$dest*") { [Environment]::SetEnvironmentVariable("Path", "$path;$dest", "User"); Write-Host "added $dest to your PATH; open a new terminal" }
Write-Host "installed $dest\croptop.exe"
Write-Host "run: croptop"
