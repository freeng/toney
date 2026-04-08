param(
  [string]$MessageService = "http://127.0.0.1:8082",
  [string]$ProfileService = "http://127.0.0.1:8083",
  [int]$TimeoutSeconds = 30,
  [string]$OutputPath = ""
)

$ErrorActionPreference = "Stop"
$actor = "seed-demo-data"

function New-RandomPhone {
  $suffix = Get-Random -Minimum 10000000 -Maximum 99999999
  return "139$($suffix.ToString('D8'))"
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

function Import-Message {
  param(
    [string]$Phone,
    [string]$Content,
    [datetimeoffset]$SentAt
  )

  $body = '{"phone":"' + $Phone + '","content":"' + $Content + '","sent_at":"' + $SentAt.ToString("yyyy-MM-ddTHH:mm:sszzz") + '"}'
  return Invoke-RestMethod -Method POST -Uri "$MessageService/messages/import" -ContentType "application/json" -Body $body
}

function Get-Profile {
  param([string]$Phone)

  return Invoke-RestMethod -Method GET -Uri "$ProfileService/profiles/by-phone/$Phone" -Headers @{ "X-Actor" = $actor }
}

function Get-Tags {
  param([int64]$UserId)

  return Invoke-RestMethod -Method GET -Uri "$ProfileService/tags/users/$UserId"
}

function Invoke-RebuildProfile {
  param([int64]$UserId)

  return Invoke-RestMethod -Method POST -Uri "$ProfileService/profiles/rebuild/$UserId"
}

function Build-SeedCase {
  param(
    [string]$Name,
    [string]$Phone,
    [scriptblock]$Seeder,
    [scriptblock]$Ready
  )

  $seeded = & $Seeder
  $userId = [int64]$seeded.message.user_id
  $profile = Wait-Until -Description ($Name + " profile") -Script {
    $current = $null
    try {
      $current = Get-Profile -Phone $Phone
    } catch {
      try {
        $current = Invoke-RebuildProfile -UserId $userId
      } catch {
        return $null
      }
    }
    $tags = Get-Tags -UserId $userId
    $ready = & $Ready $current $tags
    if ($ready) {
      return [pscustomobject]@{
        profile = $current
        tags = $tags
      }
    }
    return $null
  }

  return [pscustomobject]@{
    name = $Name
    phone = $Phone
    user_id = $userId
    profile = $profile.profile
    tags = $profile.tags.items
  }
}

$now = [datetimeoffset]::Now
$results = @()

$registerPhone = New-RandomPhone
$results += Build-SeedCase -Name "register_user" -Phone $registerPhone -Seeder {
  Import-Message -Phone $registerPhone -Content "\u3010\u67d0\u5e73\u53f0\u3011\u60a8\u6b63\u5728\u6ce8\u518c\uff0c\u9a8c\u8bc1\u7801\u662f135790\uff0c\u8bf7\u52ff\u6cc4\u9732\u3002" -SentAt $now
} -Ready {
  param($profile, $tags)
  return $profile.journey_stage -eq "register" -and $null -ne ($tags.items | Where-Object { $_.tag_code -eq "intent_register" } | Select-Object -First 1)
}

$deliveryPhone = New-RandomPhone
$results += Build-SeedCase -Name "delivery_user" -Phone $deliveryPhone -Seeder {
  Import-Message -Phone $deliveryPhone -Content "\u3010\u67d0\u7535\u5546\u3011\u60a8\u8d2d\u4e70\u7684\u5546\u54c1\u5df2\u53d1\u8d27\uff0c\u5feb\u9012\u5355\u53f7SF123456" -SentAt $now.AddMinutes(-10)
} -Ready {
  param($profile, $tags)
  return $profile.journey_stage -eq "delivery" -and $null -ne ($tags.items | Where-Object { $_.tag_code -eq "biz_theme_logistics" } | Select-Object -First 1)
}

$paymentPhone = New-RandomPhone
$results += Build-SeedCase -Name "payment_user" -Phone $paymentPhone -Seeder {
  Import-Message -Phone $paymentPhone -Content "\u3010\u67d0\u94f6\u884c\u3011\u60a8\u5c3e\u53f78899\u8d26\u6237\u652f\u4ed8\u6210\u529f\uff0c\u6263\u6b3e88.00\u5143\u3002" -SentAt $now.AddMinutes(-30)
} -Ready {
  param($profile, $tags)
  return $profile.journey_stage -eq "transaction" -and $null -ne ($tags.items | Where-Object { $_.tag_code -eq "intent_payment" } | Select-Object -First 1)
}

$afterSalePhone = New-RandomPhone
$results += Build-SeedCase -Name "after_sale_user" -Phone $afterSalePhone -Seeder {
  Import-Message -Phone $afterSalePhone -Content "\u3010\u67d0\u5e73\u53f0\u3011\u60a8\u7684\u8ba2\u5355\u5df2\u9000\u6b3e\uff0c\u9000\u6b3e\u5230\u8d26\u8bf7\u6ce8\u610f\u67e5\u6536\u3002" -SentAt $now.AddHours(-2)
} -Ready {
  param($profile, $tags)
  return $profile.journey_stage -eq "after_sale" -and $null -ne ($tags.items | Where-Object { $_.tag_code -eq "biz_theme_finance" } | Select-Object -First 1)
}

$riskPhone = New-RandomPhone
$results += Build-SeedCase -Name "high_auth_risk_user" -Phone $riskPhone -Seeder {
  $platforms = @("\u3010\u652f\u4ed8\u5b9d\u3011", "\u3010\u4eac\u4e1c\u3011", "\u3010\u7f8e\u56e2\u3011", "\u3010\u62fc\u591a\u591a\u3011", "\u3010\u67d0\u94f6\u884c\u3011")
  $latest = $null
  for ($i = 0; $i -lt $platforms.Count; $i++) {
    $sentAt = $now.AddHours(-1 * $i)
    $content = $platforms[$i] + "\u60a8\u7684\u9a8c\u8bc1\u7801\u662f" + (111100 + $i) + "\uff0c5\u5206\u949f\u5185\u6709\u6548\u3002"
    $latest = Import-Message -Phone $riskPhone -Content $content -SentAt $sentAt
  }
  return $latest
} -Ready {
  param($profile, $tags)
  return $profile.risk_level -eq "high" -and $null -ne ($tags.items | Where-Object { $_.tag_code -eq "risk_high_verification_code_rate" } | Select-Object -First 1)
}

$silentPhone = New-RandomPhone
$results += Build-SeedCase -Name "silent_user" -Phone $silentPhone -Seeder {
  Import-Message -Phone $silentPhone -Content "\u3010\u67d0\u7535\u5546\u3011\u60a8\u8d2d\u4e70\u7684\u5546\u54c1\u5df2\u7b7e\u6536\uff0c\u6b22\u8fce\u518d\u6b21\u9009\u8d2d\u3002" -SentAt $now.AddDays(-45)
} -Ready {
  param($profile, $tags)
  return $profile.journey_stage -eq "silent" -and [int]$profile.last_message_gap_days -ge 30
}

$travelRenewPhone = New-RandomPhone
$results += Build-SeedCase -Name "travel_renew_user" -Phone $travelRenewPhone -Seeder {
  Import-Message -Phone $travelRenewPhone -Content "\u3010\u67d0\u51fa\u884c\u3011\u60a8\u7684\u4f1a\u5458\u5230\u671f\uff0c\u8bf7\u53ca\u65f6\u7eed\u8d39\uff0c\u673a\u7968\u9152\u5e97\u6743\u76ca\u5373\u5c06\u5931\u6548\u3002" -SentAt $now.AddMinutes(-15)
} -Ready {
  param($profile, $tags)
  return ($profile.top_biz_themes -contains "travel") -and ($profile.intents -contains "membership_renew")
}

$sensitiveRiskPhone = New-RandomPhone
$results += Build-SeedCase -Name "sensitive_risk_user" -Phone $sensitiveRiskPhone -Seeder {
  Import-Message -Phone $sensitiveRiskPhone -Content "\u3010\u67d0\u5e73\u53f0\u3011\u60a8\u5df2\u4e25\u91cd\u903e\u671f\uff0c\u8d26\u6237\u53ef\u80fd\u88ab\u51bb\u7ed3\u5e76\u8fdb\u5165\u9ed1\u540d\u5355\uff0c\u8bf7\u5c3d\u5feb\u5904\u7406\u3002" -SentAt $now.AddMinutes(-20)
} -Ready {
  param($profile, $tags)
  return $profile.risk_level -eq "high" -and $null -ne ($tags.items | Where-Object { $_.tag_code -eq "risk_sensitive_keywords" } | Select-Object -First 1)
}

$abnormalNightPhone = New-RandomPhone
$results += Build-SeedCase -Name "abnormal_night_user" -Phone $abnormalNightPhone -Seeder {
  $latest = $null
  $nightOffsets = @(0, 20, 40, 60)
  foreach ($offset in $nightOffsets) {
    $latest = Import-Message -Phone $abnormalNightPhone -Content "\u3010\u67d0\u7535\u5546\u3011\u591c\u95f4\u6d3b\u52a8\u63d0\u9192\uff0c\u8ba2\u5355\u4f18\u60e0\u5238\u5df2\u53d1\u653e\u3002" -SentAt $now.Date.AddHours(1).AddMinutes($offset)
  }
  return $latest
} -Ready {
  param($profile, $tags)
  return $profile.risk_level -eq "medium" -and [bool]$profile.night_message_ratio_high -eq $true -and $profile.dominant_time_slot -eq "night"
}

$result = [pscustomobject]@{
  passed = $true
  seeded_at = Get-Date
  total = $results.Count
  items = $results
}

$json = $result | ConvertTo-Json -Depth 10
if (-not [string]::IsNullOrWhiteSpace($OutputPath)) {
  $directory = Split-Path -Parent $OutputPath
  if (-not [string]::IsNullOrWhiteSpace($directory)) {
    New-Item -ItemType Directory -Force -Path $directory | Out-Null
  }
  Set-Content -Path $OutputPath -Value $json -Encoding UTF8
}

$json
