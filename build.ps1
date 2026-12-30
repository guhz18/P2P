param([string]$Sdk=$env:ANDROID_HOME,[string]$Jdk=$env:JAVA_HOME)
$ErrorActionPreference='Stop'
$root=$PSScriptRoot
. "$root/toolchain.ps1"
if (!$Sdk -and (Test-Path 'D:/SoftwareSet/AndroidSdk')) {$Sdk='D:/SoftwareSet/AndroidSdk'}
if (!$Jdk -and (Test-Path 'D:/SoftwareSet/Java/JDK19/jdk-19.0.2')) {$Jdk='D:/SoftwareSet/Java/JDK19/jdk-19.0.2'}
if (!$Sdk -or !$Jdk){throw 'Set ANDROID_HOME and JAVA_HOME or specify -Sdk and -Jdk.'}
New-Item -Type Directory -Force "$root/dist" | Out-Null
function Assert-BuildSucceeded {if ($LASTEXITCODE -ne 0){throw "Command failed ($LASTEXITCODE)"}}
Push-Location "$root/desktop"
try {
    $env:GOOS="windows"
    go tool rsrc -arch amd64 -ico mobile.ico -o icon_windows_amd64.syso
    Assert-BuildSucceeded
    go test -count=1 .
    Assert-BuildSucceeded
    go vet .
    Assert-BuildSucceeded
    go build -trimpath -ldflags '-s -w -H=windowsgui' -o ../dist/MobileInputWiFi.exe .
    Assert-BuildSucceeded
    $env:GOOS="linux"
    go vet .
    Assert-BuildSucceeded
    go build -trimpath -ldflags '-s -w' -o ../dist/MobileInputWiFi .
    Assert-BuildSucceeded
} finally {
    $env:GOOS="windows"
    Pop-Location
}
& "$root/android/build.ps1" -Sdk $Sdk -Jdk $Jdk
python "$root/package_release.py"
Assert-BuildSucceeded
