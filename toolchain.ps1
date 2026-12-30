param()
$root=$PSScriptRoot
$go=Join-Path $root '.tools/go'
if (!(Test-Path "$go/bin/go.exe")) { $go=Join-Path $root '../TypeMobile_WiFi/.tools/go' }
if (Test-Path "$go/bin/go.exe") {
   $env:GOROOT=(Resolve-Path $go).Path
   $env:GOPATH=(Join-Path $root '.tools/gopath')
   $env:GOCACHE=(Join-Path $root '.tools/gocache')
   $env:PATH="$env:GOROOT\bin;$env:PATH"
}
$env:CGO_ENABLED='0'
$env:GOARCH='amd64'
