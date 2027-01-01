$ErrorActionPreference = 'Stop'
$previousOS = $env:GOOS
$previousArch = $env:GOARCH
try {
 $env:GOOS = 'js'
 $env:GOARCH = 'wasm'
 go build -trimpath -ldflags '-s -w' -o web/preview.wasm preview_js.go model.go heat.go modes.go
 if ($LASTEXITCODE -ne 0) {throw 'WebAssembly build failed'}
 Copy-Item -LiteralPath "$(go env GOROOT)/lib/wasm/wasm_exec.js" -Destination web/wasm_exec.js -Force
 Copy-Item -LiteralPath "$(go env GOROOT)/LICENSE" -Destination web/GO-LICENSE.txt -Force
} finally {$env:GOOS=$previousOS; $env:GOARCH=$previousArch}
