#Requires -Version 7.0
# SPDX-License-Identifier: LicenseRef-MITNC-1.1
# Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
param([string]$Exe = (Join-Path $PSScriptRoot 'dist/noca-api-demo.exe'))

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $false
$OutputEncoding = [Text.UTF8Encoding]::new($false)
$Exe = (Get-Item -LiteralPath $Exe).FullName

function Invoke-DemoCheck([string[]]$Command, [string]$Payload, [switch]$Reject) {
    $lines = $Payload | & $Exe @Command 2>&1
    if ($Reject) {
        if ($LASTEXITCODE -eq 0 -or ($lines -join '') -match 'NEVER_ECHO') {
            throw "Unexpected acceptance or input disclosure in $Command"
        }
        return
    }
    if ($LASTEXITCODE -ne 0) { throw "Command failed: $Command" }
    try { ($lines -join '') | ConvertFrom-Json }
    catch { throw "Invalid JSON from $Command" }
}

$pack = 'api','pack'
$unpack = 'api','unpack'
$sample = '{"model":"demo-model","text":"hello","stream":false}'
$text = Invoke-DemoCheck $pack $sample
if ($text.input -cne 'hello' -or $text.model -cne 'demo-model' -or
    $text.store -ne $false -or $text.stream -ne $false) { throw 'Text envelope failed' }

$png = 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII='
$payload = @{model='demo-model'; text='pixel'; image=$png; stream=$true} | ConvertTo-Json -Compress
$picture = Invoke-DemoCheck $pack $payload
$parts = $picture.input[0].content
if ($picture.stream -ne $true -or $picture.input[0].role -cne 'user' -or
    $parts[0].type -cne 'input_text' -or $parts[0].text -cne 'pixel' -or
    $parts[1].type -cne 'input_image' -or $parts[1].image_url -cne $png) { throw 'Image envelope failed' }

$reply = '{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"ok"}]}]}'
$delta = 'data: {"type":"response.output_text.delta","delta":"ok"}'
$end = 'data: {"type":"response.completed","response":{"status":"completed"}}'
$events = $delta,$end,'data: [DONE]' -join ([Environment]::NewLine * 2)
foreach ($body in $reply,$events) {
    if ((Invoke-DemoCheck $unpack $body).text -cne 'ok') { throw 'Response decoding failed' }
}

Invoke-DemoCheck $pack '{"model":"demo","text":"x","extra":"NEVER_ECHO"}' -Reject
Invoke-DemoCheck $pack '{"model":"demo","text":"x","text":"NEVER_ECHO"}' -Reject
Invoke-DemoCheck $unpack '{"error":{"message":"NEVER_ECHO"}}' -Reject
Invoke-DemoCheck $unpack $delta -Reject
Invoke-DemoCheck @('gateway','--help') $sample -Reject
Invoke-DemoCheck @('--config=unused','api','pack') $sample -Reject
'PASS: offline text, PNG, JSON, SSE, rejected inputs and restricted commands.'
