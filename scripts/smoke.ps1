param(
  [string]$UserService = "http://127.0.0.1:8081",
  [string]$MessageService = "http://127.0.0.1:8082",
  [string]$ProfileService = "http://127.0.0.1:8083"
)

function New-RandomPhone {
  $suffix = Get-Random -Minimum 10000000 -Maximum 99999999
  return "139$($suffix.ToString('D8'))"
}

$phone = New-RandomPhone
$body = '{"phone":"' + $phone + '","content":"\u3010\u67d0\u7535\u5546\u3011\u60a8\u8d2d\u4e70\u7684\u5546\u54c1\u5df2\u53d1\u8d27\uff0c\u5feb\u9012\u5355\u53f7SF123456","sent_at":"2026-04-07T10:30:00+08:00"}'

Write-Host "Import message..."
$result = Invoke-RestMethod -Method POST -Uri "$MessageService/messages/import" -ContentType "application/json" -Body $body
$result | ConvertTo-Json -Depth 6

Start-Sleep -Seconds 2

Write-Host "Query user..."
Invoke-RestMethod -Method GET -Uri "$UserService/users/by-phone/$phone" | ConvertTo-Json -Depth 6

Write-Host "Query profile..."
Invoke-RestMethod -Method GET -Uri "$ProfileService/profiles/by-phone/$phone" -Headers @{ "X-Actor" = "smoke-test" } | ConvertTo-Json -Depth 6
