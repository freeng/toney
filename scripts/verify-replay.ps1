param(
  [string]$MessageService = "http://127.0.0.1:8082",
  [string]$TagService = "http://127.0.0.1:8084",
  [int]$TimeoutSeconds = 15
)

$ErrorActionPreference = "Stop"

function New-RandomPhone {
  $suffix = Get-Random -Minimum 10000000 -Maximum 99999999
  return "137$($suffix.ToString('D8'))"
}

$phone = New-RandomPhone
$sentAt = (Get-Date).ToString("yyyy-MM-ddTHH:mm:sszzz")
$body = '{"phone":"' + $phone + '","content":"\u3010\u67d0\u7535\u5546\u3011\u60a8\u8d2d\u4e70\u7684\u5546\u54c1\u5df2\u53d1\u8d27\uff0c\u5feb\u9012\u5355\u53f7SF123456","sent_at":"' + $sentAt + '"}'

$import = Invoke-RestMethod -Method POST -Uri "$MessageService/messages/import" -ContentType "application/json" -Body $body
Start-Sleep -Seconds 2

$timeoutValue = "${TimeoutSeconds}s"
$output = go run ./cmd/verify-replay -message-id $import.message.id -tag-service-url $TagService -timeout $timeoutValue

if ($LASTEXITCODE -ne 0) {
  throw "verify-replay failed"
}

$output
