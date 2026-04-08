param(
  [string]$UserService = "http://127.0.0.1:8081",
  [string]$MessageService = "http://127.0.0.1:8082",
  [string]$TagService = "http://127.0.0.1:8084",
  [string]$ProfileService = "http://127.0.0.1:8083",
  [int]$LoadCount = 50,
  [int]$TimeoutSeconds = 30,
  [string]$OutputPath = "",
  [switch]$SkipLoad,
  [switch]$SkipReplay
)

$ErrorActionPreference = "Stop"
$repoRoot = Split-Path -Parent $PSScriptRoot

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

function Wait-HttpOk {
  param(
    [string]$Uri,
    [int]$Timeout = 20
  )

  $deadline = (Get-Date).AddSeconds($Timeout)
  while ((Get-Date) -lt $deadline) {
    try {
      $response = Invoke-WebRequest -Method GET -Uri $Uri -UseBasicParsing
      if ($response.StatusCode -eq 200) {
        return
      }
    } catch {
    }
    Start-Sleep -Milliseconds 500
  }

  throw "timeout waiting for $Uri"
}

function Invoke-Step {
  param(
    [string]$Name,
    [scriptblock]$Script
  )

  $result = & $Script
  return [pscustomobject]@{
    name = $Name
    result = $result
  }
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

function Start-DedicatedReplayWorker {
  param(
    [string]$RepoRoot,
    [int]$Timeout
  )

  $port = Get-Random -Minimum 18100 -Maximum 18199
  $queue = "tag.sms_message_created.releasecheck." + [guid]::NewGuid().ToString("N")
  $stdout = Join-Path ([System.IO.Path]::GetTempPath()) ("tag-release-check-" + [guid]::NewGuid().ToString("N") + ".out.log")
  $stderr = Join-Path ([System.IO.Path]::GetTempPath()) ("tag-release-check-" + [guid]::NewGuid().ToString("N") + ".err.log")

  $command = "& { Set-Location '" + $RepoRoot + "'; `$env:TAG_SERVICE_HTTP_ADDR=':" + $port + "'; `$env:TAG_SERVICE_QUEUE_SMS_MESSAGE_CREATED='" + $queue + "'; `$env:TAG_SERVICE_ENABLE_MAINTENANCE_LOOP='false'; go run ./services/tag-service/cmd/server }"
  $process = Start-Process -FilePath "powershell" -ArgumentList @("-NoProfile", "-Command", $command) -RedirectStandardOutput $stdout -RedirectStandardError $stderr -PassThru -WindowStyle Hidden

  try {
    Wait-HttpOk -Uri ("http://127.0.0.1:" + $port + "/healthz") -Timeout $Timeout
  } catch {
    if (-not $process.HasExited) {
      Stop-Process -Id $process.Id -Force
    }
    $errorLog = ""
    if (Test-Path $stderr) {
      $errorLog = Get-Content $stderr | Out-String
    }
    throw ("failed to start dedicated replay worker: " + $errorLog)
  }

  $servicePid = 0
  $listener = netstat -ano | Select-String (":" + $port + " ") | Select-Object -First 1
  if ($null -ne $listener) {
    $parts = ($listener.ToString() -split "\s+") | Where-Object { $_ -ne "" }
    if ($parts.Length -ge 5) {
      $servicePid = [int]$parts[-1]
    }
  }

  return [pscustomobject]@{
    launcher_process = $process
    service_pid = $servicePid
    port = $port
    queue = $queue
    stdout = $stdout
    stderr = $stderr
    base_url = "http://127.0.0.1:$port"
  }
}

$steps = @()
$replayWorker = $null
$result = $null
$failed = $false

try {
  $steps += Invoke-Step -Name "smoke" -Script {
    & "$PSScriptRoot\\smoke.ps1" -UserService $UserService -MessageService $MessageService -ProfileService $ProfileService | Out-Null
    return [pscustomobject]@{ passed = $true }
  }

  $steps += Invoke-Step -Name "acceptance" -Script {
    $raw = & "$PSScriptRoot\\acceptance.ps1" -UserService $UserService -MessageService $MessageService -ProfileService $ProfileService -TimeoutSeconds $TimeoutSeconds
    return ($raw | ConvertFrom-Json)
  }

  $steps += Invoke-Step -Name "task-runtime" -Script {
    $raw = & "$PSScriptRoot\\task-runtime-check.ps1" -MessageService $MessageService -ProfileService $ProfileService -TimeoutSeconds $TimeoutSeconds
    return ($raw | ConvertFrom-Json)
  }

  if (-not $SkipLoad -and $LoadCount -gt 0) {
    $steps += Invoke-Step -Name "load-sample" -Script {
      $messageBefore = Get-Metrics -BaseUrl $MessageService
      $profileBefore = Get-Metrics -BaseUrl $ProfileService

      & "$PSScriptRoot\\load-sample.ps1" -BaseUrl $MessageService -Count $LoadCount | Out-Null

      $deadline = (Get-Date).AddSeconds($TimeoutSeconds)
      do {
        Start-Sleep -Milliseconds 500
        $profileAfter = Get-Metrics -BaseUrl $ProfileService
        $processed = (Get-MetricValue -Metrics $profileAfter -Name "consumer_messages_total") - (Get-MetricValue -Metrics $profileBefore -Name "consumer_messages_total")
      } while ($processed -lt $LoadCount -and (Get-Date) -lt $deadline)

      $messageAfter = Get-Metrics -BaseUrl $MessageService
      $profileAfter = Get-Metrics -BaseUrl $ProfileService

      $requestDelta = (Get-MetricValue -Metrics $messageAfter -Name "http_requests_total") - (Get-MetricValue -Metrics $messageBefore -Name "http_requests_total")
      $consumerDelta = (Get-MetricValue -Metrics $profileAfter -Name "consumer_messages_total") - (Get-MetricValue -Metrics $profileBefore -Name "consumer_messages_total")
      $consumerFailures = (Get-MetricValue -Metrics $profileAfter -Name "consumer_failures_total") - (Get-MetricValue -Metrics $profileBefore -Name "consumer_failures_total")

      Assert-True ($requestDelta -ge $LoadCount) "message-service http_requests_total should increase"
      Assert-True ($consumerDelta -ge 1) "profile-service consumer_messages_total should increase"
      Assert-True ($consumerFailures -eq 0) "profile-service consumer_failures_total should not increase during load"

      return [pscustomobject]@{
        passed = $true
        load_count = $LoadCount
        consumer_lag_detected = ($consumerDelta -lt $LoadCount)
        metrics_delta = [pscustomobject]@{
          message_http_requests_total = $requestDelta
          profile_consumer_messages_total = $consumerDelta
          profile_consumer_failures_total = $consumerFailures
        }
      }
    }
  }

  if (-not $SkipReplay) {
    $steps += Invoke-Step -Name "verify-replay" -Script {
      $replayWorker = Start-DedicatedReplayWorker -RepoRoot $repoRoot -Timeout $TimeoutSeconds
      $raw = & "$PSScriptRoot\\verify-replay.ps1" -MessageService $MessageService -TagService $replayWorker.base_url -TimeoutSeconds $TimeoutSeconds
      return ($raw | ConvertFrom-Json)
    }
  }

  $result = [pscustomobject]@{
    passed = $true
    checked_at = Get-Date
    steps = $steps
  }
} catch {
  $failed = $true
  $result = [pscustomobject]@{
    passed = $false
    checked_at = Get-Date
    error = $_.Exception.Message
    steps = $steps
  }
} finally {
  if ($null -ne $replayWorker -and $replayWorker.service_pid -gt 0) {
    Stop-Process -Id $replayWorker.service_pid -Force -ErrorAction SilentlyContinue
  }
  if ($null -ne $replayWorker -and $null -ne $replayWorker.launcher_process -and -not $replayWorker.launcher_process.HasExited) {
    Stop-Process -Id $replayWorker.launcher_process.Id -Force -ErrorAction SilentlyContinue
  }
}

if ($null -eq $result) {
  $failed = $true
  $result = [pscustomobject]@{
    passed = $false
    checked_at = Get-Date
    error = "release-check produced no result"
    steps = $steps
  }
}

if ($failed) {
  Emit-Result -Result $result -ExitCode 1
}

Emit-Result -Result $result
