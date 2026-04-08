param(
  [string]$MessageService = "http://127.0.0.1:8082",
  [string]$TagService = "http://127.0.0.1:8084",
  [string]$ProfileService = "http://127.0.0.1:8083",
  [int]$Count = 100,
  [int]$PhonePoolSize = 20,
  [int]$TimeoutSeconds = 30,
  [string]$OutputPath = ""
)

$ErrorActionPreference = "Stop"

function Assert-True {
  param(
    [bool]$Condition,
    [string]$Message
  )

  if (-not $Condition) {
    throw $Message
  }
}

function Get-Metrics {
  param([string]$BaseUrl)

  return Invoke-RestMethod -Method GET -Uri "$BaseUrl/metrics"
}

function Get-MetricValue {
  param(
    [object]$Metrics,
    [string]$Name
  )

  if ($null -eq $Metrics) {
    return 0
  }

  $property = $Metrics.PSObject.Properties[$Name]
  if ($null -eq $property) {
    return 0
  }

  return [int64]$property.Value
}

function Emit-Result {
  param(
    [object]$Result,
    [int]$ExitCode = 0
  )

  $json = $Result | ConvertTo-Json -Depth 10 -Compress
  if (-not [string]::IsNullOrWhiteSpace($OutputPath)) {
    $directory = Split-Path -Parent $OutputPath
    if (-not [string]::IsNullOrWhiteSpace($directory)) {
      New-Item -ItemType Directory -Force -Path $directory | Out-Null
    }
    Set-Content -Path $OutputPath -Value $json -Encoding UTF8
  }

  Write-Output $json
  if ($ExitCode -ne 0) {
    exit $ExitCode
  }
}

function Get-Percentile {
  param(
    [double[]]$Values,
    [double]$Percent
  )

  if ($null -eq $Values -or $Values.Count -eq 0) {
    return 0
  }

  $sorted = $Values | Sort-Object
  $index = [Math]::Ceiling(($Percent / 100.0) * $sorted.Count) - 1
  if ($index -lt 0) {
    $index = 0
  }
  if ($index -ge $sorted.Count) {
    $index = $sorted.Count - 1
  }
  return [Math]::Round([double]$sorted[$index], 2)
}

function Build-LatencySummary {
  param([double[]]$Values)

  if ($null -eq $Values -or $Values.Count -eq 0) {
    return [pscustomobject]@{
      min = 0
      avg = 0
      p50 = 0
      p95 = 0
      max = 0
    }
  }

  $measure = $Values | Measure-Object -Minimum -Maximum -Average
  return [pscustomobject]@{
    min = [Math]::Round([double]$measure.Minimum, 2)
    avg = [Math]::Round([double]$measure.Average, 2)
    p50 = Get-Percentile -Values $Values -Percent 50
    p95 = Get-Percentile -Values $Values -Percent 95
    max = [Math]::Round([double]$measure.Maximum, 2)
  }
}

function Get-MessagePhone {
  param(
    [int]$Index,
    [int]$PoolSize
  )

  $poolIndex = ($Index - 1) % $PoolSize
  return ("139{0:D8}" -f (10000000 + $poolIndex))
}

$result = $null
$failed = $false

try {
  Assert-True ($Count -gt 0) "Count must be > 0"
  Assert-True ($PhonePoolSize -gt 0) "PhonePoolSize must be > 0"

  $messageBefore = Get-Metrics -BaseUrl $MessageService
  $tagBefore = Get-Metrics -BaseUrl $TagService
  $profileBefore = Get-Metrics -BaseUrl $ProfileService

  $latencies = New-Object System.Collections.Generic.List[double]
  $failures = New-Object System.Collections.Generic.List[object]
  $successCount = 0
  $startedAt = Get-Date

  for ($i = 1; $i -le $Count; $i++) {
    $phone = Get-MessagePhone -Index $i -PoolSize $PhonePoolSize
    $body = @{
      phone = $phone
      content = "【某平台】系统压测验证码是123456，请勿泄露。load-$i-" + [guid]::NewGuid().ToString("N")
      sent_at = (Get-Date).ToString("yyyy-MM-ddTHH:mm:sszzz")
    } | ConvertTo-Json

    $watch = [System.Diagnostics.Stopwatch]::StartNew()
    try {
      $response = Invoke-RestMethod -Method POST -Uri "$MessageService/messages/import" -ContentType "application/json" -Body $body
      $watch.Stop()
      [void]$latencies.Add([double]$watch.Elapsed.TotalMilliseconds)
      if ($null -ne $response) {
        $successCount++
      }
    } catch {
      $watch.Stop()
      $statusCode = 0
      $errorText = $_.Exception.Message
      if ($null -ne $_.Exception.Response) {
        try {
          $statusCode = [int]$_.Exception.Response.StatusCode
        } catch {
        }
      }
      [void]$failures.Add([pscustomobject]@{
        index = $i
        phone = $phone
        status_code = $statusCode
        error = $errorText
      })
    }
  }

  $totalElapsedMs = [Math]::Round(((Get-Date) - $startedAt).TotalMilliseconds, 2)
  $deadline = (Get-Date).AddSeconds($TimeoutSeconds)
  $tagAfter = $tagBefore
  $profileAfter = $profileBefore

  do {
    Start-Sleep -Milliseconds 500
    $tagAfter = Get-Metrics -BaseUrl $TagService
    $profileAfter = Get-Metrics -BaseUrl $ProfileService

    $tagProcessed = (Get-MetricValue -Metrics $tagAfter -Name "consumer_messages_total") - (Get-MetricValue -Metrics $tagBefore -Name "consumer_messages_total")
    $profileProcessed = (Get-MetricValue -Metrics $profileAfter -Name "consumer_messages_total") - (Get-MetricValue -Metrics $profileBefore -Name "consumer_messages_total")
  } while (($tagProcessed -lt $successCount -or $profileProcessed -lt $successCount) -and (Get-Date) -lt $deadline)

  $messageAfter = Get-Metrics -BaseUrl $MessageService
  $tagAfter = Get-Metrics -BaseUrl $TagService
  $profileAfter = Get-Metrics -BaseUrl $ProfileService

  $messageHttpDelta = (Get-MetricValue -Metrics $messageAfter -Name "http_requests_total") - (Get-MetricValue -Metrics $messageBefore -Name "http_requests_total")
  $tagConsumerDelta = (Get-MetricValue -Metrics $tagAfter -Name "consumer_messages_total") - (Get-MetricValue -Metrics $tagBefore -Name "consumer_messages_total")
  $tagFailureDelta = (Get-MetricValue -Metrics $tagAfter -Name "consumer_failures_total") - (Get-MetricValue -Metrics $tagBefore -Name "consumer_failures_total")
  $tagPublisherDelta = (Get-MetricValue -Metrics $tagAfter -Name "publisher_messages_total") - (Get-MetricValue -Metrics $tagBefore -Name "publisher_messages_total")
  $profileConsumerDelta = (Get-MetricValue -Metrics $profileAfter -Name "consumer_messages_total") - (Get-MetricValue -Metrics $profileBefore -Name "consumer_messages_total")
  $profileFailureDelta = (Get-MetricValue -Metrics $profileAfter -Name "consumer_failures_total") - (Get-MetricValue -Metrics $profileBefore -Name "consumer_failures_total")

  $latencySummary = Build-LatencySummary -Values $latencies.ToArray()
  $throughput = 0
  if ($totalElapsedMs -gt 0) {
    $throughput = [Math]::Round(($successCount * 1000.0) / $totalElapsedMs, 2)
  }

  $result = [pscustomobject]@{
    passed = ($failures.Count -eq 0 -and $tagFailureDelta -eq 0 -and $profileFailureDelta -eq 0 -and $tagConsumerDelta -ge $successCount -and $profileConsumerDelta -ge $successCount)
    checked_at = Get-Date
    count = $Count
    phone_pool_size = $PhonePoolSize
    requests = [pscustomobject]@{
      attempted = $Count
      succeeded = $successCount
      failed = $failures.Count
      total_elapsed_ms = $totalElapsedMs
      throughput_rps = $throughput
      latency_ms = $latencySummary
    }
    consumers = [pscustomobject]@{
      expected = $successCount
      tag_processed = $tagConsumerDelta
      profile_processed = $profileConsumerDelta
      tag_failures = $tagFailureDelta
      profile_failures = $profileFailureDelta
      tag_lag_detected = ($tagConsumerDelta -lt $successCount)
      profile_lag_detected = ($profileConsumerDelta -lt $successCount)
    }
    metrics_delta = [pscustomobject]@{
      message = [pscustomobject]@{
        http_requests_total = $messageHttpDelta
      }
      tag = [pscustomobject]@{
        consumer_messages_total = $tagConsumerDelta
        consumer_failures_total = $tagFailureDelta
        publisher_messages_total = $tagPublisherDelta
      }
      profile = [pscustomobject]@{
        consumer_messages_total = $profileConsumerDelta
        consumer_failures_total = $profileFailureDelta
      }
    }
    failures = $failures
  }

  Assert-True ($result.requests.failed -eq 0) "load requests should all succeed"
  Assert-True ($result.consumers.tag_failures -eq 0) "tag-service consumer_failures_total should not increase during load"
  Assert-True ($result.consumers.profile_failures -eq 0) "profile-service consumer_failures_total should not increase during load"
  Assert-True (-not $result.consumers.tag_lag_detected) "tag-service consumer lag detected"
  Assert-True (-not $result.consumers.profile_lag_detected) "profile-service consumer lag detected"
} catch {
  $failed = $true
  if ($null -eq $result) {
    $result = [pscustomobject]@{
      passed = $false
      checked_at = Get-Date
      error = $_.Exception.Message
    }
  } else {
    $result | Add-Member -NotePropertyName error -NotePropertyValue $_.Exception.Message -Force
    $result.passed = $false
  }
}

if ($failed) {
  Emit-Result -Result $result -ExitCode 1
}

Emit-Result -Result $result
