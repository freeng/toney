param(
  [string]$BaseUrl = "http://127.0.0.1:8082",
  [int]$Count = 50
)

for ($i = 1; $i -le $Count; $i++) {
  $body = @{
    phone = "13800138000"
    content = "【某平台】您的验证码是123456，请勿泄露。$i"
    sent_at = (Get-Date).ToString("yyyy-MM-ddTHH:mm:sszzz")
  } | ConvertTo-Json

  Invoke-RestMethod -Method POST -Uri "$BaseUrl/messages/import" -ContentType "application/json" -Body $body | Out-Null
}

Write-Host "Sent $Count requests to $BaseUrl/messages/import"
