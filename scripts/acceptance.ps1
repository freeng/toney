param(
  [string]$UserService = "http://127.0.0.1:8081",
  [string]$MessageService = "http://127.0.0.1:8082",
  [string]$ProfileService = "http://127.0.0.1:8083",
  [int]$TimeoutSeconds = 15
)

$ErrorActionPreference = "Stop"
$actor = "acceptance-test"

function New-RandomPhone {
  $suffix = Get-Random -Minimum 10000000 -Maximum 99999999
  return "139$($suffix.ToString('D8'))"
}

function Assert-True {
  param(
    [bool]$Condition,
    [string]$Message
  )

  if (-not $Condition) {
    throw $Message
  }
}

function Wait-Until {
  param(
    [scriptblock]$Script,
    [string]$Description
  )

  $deadline = (Get-Date).AddSeconds($TimeoutSeconds)
  while ((Get-Date) -lt $deadline) {
    try {
      $value = & $Script
      if ($null -ne $value) {
        return $value
      }
    } catch {
    }
    Start-Sleep -Milliseconds 500
  }

  throw "timeout waiting for $Description"
}

$results = @()

# 1. Idempotency and register intent
$registerPhone = New-RandomPhone
$registerSentAt = (Get-Date).ToString("yyyy-MM-ddTHH:mm:sszzz")
$registerBody = '{"phone":"' + $registerPhone + '","content":"\u3010\u67d0\u5e73\u53f0\u3011\u60a8\u6b63\u5728\u6ce8\u518c\uff0c\u9a8c\u8bc1\u7801\u662f123456\uff0c\u8bf7\u52ff\u6cc4\u9732\u3002","sent_at":"' + $registerSentAt + '"}'

$firstImport = Invoke-RestMethod -Method POST -Uri "$MessageService/messages/import" -ContentType "application/json" -Body $registerBody
$secondImport = Invoke-RestMethod -Method POST -Uri "$MessageService/messages/import" -ContentType "application/json" -Body $registerBody

Assert-True (-not $firstImport.duplicated) "first import should not be duplicated"
Assert-True ($secondImport.duplicated) "second import should be duplicated"
Assert-True ($firstImport.message.user_id -eq $secondImport.message.user_id) "duplicate import should reuse same user_id"

$user = Invoke-RestMethod -Method GET -Uri "$UserService/users/by-phone/$registerPhone"
Assert-True ($user.id -eq $firstImport.message.user_id) "user-service should return the same user_id"

$registerTags = Wait-Until -Description "register tags" -Script {
  $response = Invoke-RestMethod -Method GET -Uri "$ProfileService/tags/users/$($firstImport.message.user_id)"
  if ($response.items | Where-Object { $_.tag_code -eq "intent_register" }) {
    return $response
  }
  return $null
}

$registerProfile = Wait-Until -Description "register profile" -Script {
  $response = Invoke-RestMethod -Method GET -Uri "$ProfileService/profiles/by-phone/$registerPhone" -Headers @{ "X-Actor" = $actor }
  if ($response.journey_stage -eq "register") {
    return $response
  }
  return $null
}

$results += [pscustomobject]@{
  case = "register-idempotency"
  phone = $registerPhone
  user_id = [int64]$firstImport.message.user_id
  duplicated_second = [bool]$secondImport.duplicated
  journey_stage = [string]$registerProfile.journey_stage
  has_intent_register = [bool]($null -ne ($registerTags.items | Where-Object { $_.tag_code -eq "intent_register" } | Select-Object -First 1))
}

# 2. Logistics journey
$logisticsPhone = New-RandomPhone
$logisticsSentAt = (Get-Date).ToString("yyyy-MM-ddTHH:mm:sszzz")
$logisticsBody = '{"phone":"' + $logisticsPhone + '","content":"\u3010\u67d0\u7535\u5546\u3011\u60a8\u8d2d\u4e70\u7684\u5546\u54c1\u5df2\u53d1\u8d27\uff0c\u5feb\u9012\u5355\u53f7SF123456","sent_at":"' + $logisticsSentAt + '"}'

$logisticsImport = Invoke-RestMethod -Method POST -Uri "$MessageService/messages/import" -ContentType "application/json" -Body $logisticsBody

$logisticsTags = Wait-Until -Description "logistics tags" -Script {
  $response = Invoke-RestMethod -Method GET -Uri "$ProfileService/tags/users/$($logisticsImport.message.user_id)"
  if ($response.items | Where-Object { $_.tag_code -eq "biz_theme_logistics" }) {
    return $response
  }
  return $null
}

$logisticsProfile = Wait-Until -Description "logistics profile" -Script {
  $response = Invoke-RestMethod -Method GET -Uri "$ProfileService/profiles/by-phone/$logisticsPhone" -Headers @{ "X-Actor" = $actor }
  if ($response.journey_stage -eq "delivery") {
    return $response
  }
  return $null
}

$results += [pscustomobject]@{
  case = "logistics-journey"
  phone = $logisticsPhone
  user_id = [int64]$logisticsImport.message.user_id
  journey_stage = [string]$logisticsProfile.journey_stage
  has_biz_theme_logistics = [bool]($null -ne ($logisticsTags.items | Where-Object { $_.tag_code -eq "biz_theme_logistics" } | Select-Object -First 1))
}

# 3. Metrics availability
$messageMetrics = Invoke-WebRequest -Method GET -Uri "$MessageService/metrics" -UseBasicParsing
$profileMetrics = Invoke-WebRequest -Method GET -Uri "$ProfileService/metrics" -UseBasicParsing

Assert-True ($messageMetrics.StatusCode -eq 200) "message-service metrics should be available"
Assert-True ($profileMetrics.StatusCode -eq 200) "profile-service metrics should be available"

$results += [pscustomobject]@{
  case = "metrics-availability"
  message_metrics = [bool]($messageMetrics.Content -match "http_requests_total")
  profile_metrics = [bool]($profileMetrics.Content -match "http_requests_total")
}

[pscustomobject]@{
  passed = $true
  checked_at = Get-Date
  cases = $results
} | ConvertTo-Json -Depth 8
