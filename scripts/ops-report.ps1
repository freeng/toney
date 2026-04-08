param(
  [string]$UserService = "http://127.0.0.1:8081",
  [string]$MessageService = "http://127.0.0.1:8082",
  [string]$TagService = "http://127.0.0.1:8084",
  [string]$ProfileService = "http://127.0.0.1:8083",
  [string]$MySQLHost = "127.0.0.1",
  [int]$MySQLPort = 3306,
  [string]$RedisHost = "127.0.0.1",
  [int]$RedisPort = 6379,
  [string]$RabbitMQHost = "127.0.0.1",
  [int]$RabbitMQPort = 5672,
  [int]$RecentTaskSize = 5,
  [string]$Actor = "ops-report",
  [string]$OutputPath = ""
)

$ErrorActionPreference = "Stop"

function Invoke-JsonOrNull {
  param(
    [string]$Uri,
    [hashtable]$Headers = @{}
  )

  try {
    return Invoke-RestMethod -Method GET -Uri $Uri -Headers $Headers
  } catch {
    return $null
  }
}

function Invoke-WebStatus {
  param([string]$Uri)

  try {
    $response = Invoke-WebRequest -Method GET -Uri $Uri -UseBasicParsing
    return [pscustomobject]@{
      ok = ($response.StatusCode -eq 200)
      status_code = $response.StatusCode
    }
  } catch {
    $statusCode = 0
    if ($null -ne $_.Exception.Response) {
      try {
        $statusCode = [int]$_.Exception.Response.StatusCode
      } catch {
      }
    }
    return [pscustomobject]@{
      ok = $false
      status_code = $statusCode
      error = $_.Exception.Message
    }
  }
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

function Test-TcpOpen {
  param(
    [string]$Hostname,
    [int]$Port,
    [int]$TimeoutMs = 1500
  )

  $client = New-Object System.Net.Sockets.TcpClient
  try {
    $async = $client.BeginConnect($Hostname, $Port, $null, $null)
    if (-not $async.AsyncWaitHandle.WaitOne($TimeoutMs, $false)) {
      return $false
    }
    $client.EndConnect($async)
    return $true
  } catch {
    return $false
  } finally {
    $client.Close()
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

function Get-ListenerState {
  param([int[]]$Ports)

  $connections = Get-NetTCPConnection -ErrorAction SilentlyContinue | Where-Object { $Ports -contains $_.LocalPort -and $_.State -eq "Listen" }
  $items = @()
  foreach ($port in $Ports) {
    $item = $connections | Where-Object { $_.LocalPort -eq $port } | Select-Object -First 1
    $items += [pscustomobject]@{
      port = $port
      listening = ($null -ne $item)
      pid = if ($null -ne $item) { $item.OwningProcess } else { 0 }
    }
  }
  return $items
}

$headers = @{ "X-Actor" = $Actor }

$userHealth = Invoke-WebStatus -Uri "$UserService/healthz"
$messageHealth = Invoke-WebStatus -Uri "$MessageService/healthz"
$tagHealth = Invoke-WebStatus -Uri "$TagService/healthz"
$profileHealth = Invoke-WebStatus -Uri "$ProfileService/healthz"
$userReady = Invoke-JsonOrNull -Uri "$UserService/readyz"
$messageReady = Invoke-JsonOrNull -Uri "$MessageService/readyz"
$tagReady = Invoke-JsonOrNull -Uri "$TagService/readyz"
$profileReady = Invoke-JsonOrNull -Uri "$ProfileService/readyz"

$messageMetrics = Invoke-JsonOrNull -Uri "$MessageService/metrics"
$tagMetrics = Invoke-JsonOrNull -Uri "$TagService/metrics"
$profileMetrics = Invoke-JsonOrNull -Uri "$ProfileService/metrics"

$segmentTasks = Invoke-JsonOrNull -Uri "$ProfileService/segments?page=1&size=$RecentTaskSize" -Headers $headers
$profileRebuildTasks = Invoke-JsonOrNull -Uri "$ProfileService/profiles/rebuild/tasks?page=1&size=$RecentTaskSize" -Headers $headers
$profileRebuildStats = Invoke-JsonOrNull -Uri "$ProfileService/profiles/rebuild/stats" -Headers $headers
$tagRebuildTasks = Invoke-JsonOrNull -Uri "$TagService/tags/rebuild/tasks?page=1&size=$RecentTaskSize"

$ports = Get-ListenerState -Ports @(8081, 8082, 8083, 8084)

$result = [pscustomobject]@{
  passed = ($userHealth.ok -and $messageHealth.ok -and $tagHealth.ok -and $profileHealth.ok)
  checked_at = Get-Date
  health = [pscustomobject]@{
    user_service = $userHealth
    message_service = $messageHealth
    tag_service = $tagHealth
    profile_service = $profileHealth
  }
  readiness = [pscustomobject]@{
    user_service = $userReady
    message_service = $messageReady
    tag_service = $tagReady
    profile_service = $profileReady
  }
  infra = [pscustomobject]@{
    mysql = [pscustomobject]@{
      host = $MySQLHost
      port = $MySQLPort
      reachable = (Test-TcpOpen -Hostname $MySQLHost -Port $MySQLPort)
    }
    redis = [pscustomobject]@{
      host = $RedisHost
      port = $RedisPort
      reachable = (Test-TcpOpen -Hostname $RedisHost -Port $RedisPort)
    }
    rabbitmq = [pscustomobject]@{
      host = $RabbitMQHost
      port = $RabbitMQPort
      reachable = (Test-TcpOpen -Hostname $RabbitMQHost -Port $RabbitMQPort)
    }
  }
  listeners = $ports
  metrics = [pscustomobject]@{
    message = [pscustomobject]@{
      http_requests_total = Get-MetricValue -Metrics $messageMetrics -Name "http_requests_total"
      batch_import_requests_total = Get-MetricValue -Metrics $messageMetrics -Name "batch_import_requests_total"
      file_import_requests_total = Get-MetricValue -Metrics $messageMetrics -Name "file_import_requests_total"
      batch_import_failed_items_total = Get-MetricValue -Metrics $messageMetrics -Name "batch_import_failed_items_total"
      file_import_failed_items_total = Get-MetricValue -Metrics $messageMetrics -Name "file_import_failed_items_total"
    }
    tag = [pscustomobject]@{
      http_requests_total = Get-MetricValue -Metrics $tagMetrics -Name "http_requests_total"
      consumer_messages_total = Get-MetricValue -Metrics $tagMetrics -Name "consumer_messages_total"
      consumer_failures_total = Get-MetricValue -Metrics $tagMetrics -Name "consumer_failures_total"
      publisher_messages_total = Get-MetricValue -Metrics $tagMetrics -Name "publisher_messages_total"
      maintenance_runs_total = Get-MetricValue -Metrics $tagMetrics -Name "maintenance_runs_total"
      rebuild_requests_total = Get-MetricValue -Metrics $tagMetrics -Name "rebuild_requests_total"
      tag_rebuild_tasks_created_total = Get-MetricValue -Metrics $tagMetrics -Name "tag_rebuild_tasks_created_total"
      tag_rebuild_tasks_claimed_total = Get-MetricValue -Metrics $tagMetrics -Name "tag_rebuild_tasks_claimed_total"
      tag_rebuild_tasks_completed_total = Get-MetricValue -Metrics $tagMetrics -Name "tag_rebuild_tasks_completed_total"
      tag_rebuild_tasks_failed_total = Get-MetricValue -Metrics $tagMetrics -Name "tag_rebuild_tasks_failed_total"
    }
    profile = [pscustomobject]@{
      http_requests_total = Get-MetricValue -Metrics $profileMetrics -Name "http_requests_total"
      consumer_messages_total = Get-MetricValue -Metrics $profileMetrics -Name "consumer_messages_total"
      consumer_failures_total = Get-MetricValue -Metrics $profileMetrics -Name "consumer_failures_total"
      segment_tasks_created_total = Get-MetricValue -Metrics $profileMetrics -Name "segment_tasks_created_total"
      segment_tasks_claimed_total = Get-MetricValue -Metrics $profileMetrics -Name "segment_tasks_claimed_total"
      segment_tasks_completed_total = Get-MetricValue -Metrics $profileMetrics -Name "segment_tasks_completed_total"
      segment_tasks_failed_total = Get-MetricValue -Metrics $profileMetrics -Name "segment_tasks_failed_total"
      profile_rebuild_tasks_created_total = Get-MetricValue -Metrics $profileMetrics -Name "profile_rebuild_tasks_created_total"
      profile_rebuild_tasks_claimed_total = Get-MetricValue -Metrics $profileMetrics -Name "profile_rebuild_tasks_claimed_total"
      profile_rebuild_tasks_completed_total = Get-MetricValue -Metrics $profileMetrics -Name "profile_rebuild_tasks_completed_total"
      profile_rebuild_tasks_failed_total = Get-MetricValue -Metrics $profileMetrics -Name "profile_rebuild_tasks_failed_total"
    }
  }
  task_snapshot = [pscustomobject]@{
    segments = $segmentTasks
    profile_rebuild_tasks = $profileRebuildTasks
    profile_rebuild_stats = $profileRebuildStats
    tag_rebuild_tasks = $tagRebuildTasks
  }
}

Emit-Result -Result $result
