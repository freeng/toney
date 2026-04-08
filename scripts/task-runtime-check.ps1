param(
  [string]$MessageService = "http://127.0.0.1:8082",
  [string]$ProfileService = "http://127.0.0.1:8083",
  [int]$TimeoutSeconds = 20
)

$ErrorActionPreference = "Stop"
$actor = "task-runtime-check"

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

function Get-Metrics {
  param([string]$BaseUrl)

  return Invoke-RestMethod -Method GET -Uri "$BaseUrl/metrics"
}

function Import-SeedMessage {
  param(
    [string]$BaseUrl
  )

  for ($attempt = 0; $attempt -lt 5; $attempt++) {
    $phone = New-RandomPhone
    $sentAt = (Get-Date).ToString("yyyy-MM-ddTHH:mm:sszzz")
    $body = '{"phone":"' + $phone + '","content":"\u3010\u67d0\u5e73\u53f0\u3011\u60a8\u6b63\u5728\u6ce8\u518c\uff0c\u9a8c\u8bc1\u7801\u662f654321\uff0c\u8bf7\u52ff\u6cc4\u9732\u3002","sent_at":"' + $sentAt + '"}'

    try {
      $import = Invoke-RestMethod -Method POST -Uri "$BaseUrl/messages/import" -ContentType "application/json" -Body $body
      return [pscustomobject]@{
        phone = $phone
        import = $import
      }
    } catch {
      if ($attempt -eq 4) {
        throw
      }
      Start-Sleep -Milliseconds 300
    }
  }

  throw "failed to import seed message"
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

$seed = Import-SeedMessage -BaseUrl $MessageService
$phone = [string]$seed.phone
$import = $seed.import
$userId = [int64]$import.message.user_id

$profileReady = Wait-Until -Description "register profile" -Script {
  $response = Invoke-RestMethod -Method GET -Uri "$ProfileService/profiles/by-phone/$phone" -Headers @{ "X-Actor" = $actor }
  if ($response.journey_stage -eq "register") {
    return $response
  }
  return $null
}

$metricsBefore = Get-Metrics -BaseUrl $ProfileService

$segmentBody = @'
{
  "conditions": [
    {
      "scope": "profile",
      "tag_code": "journey_stage",
      "op": "eq",
      "value": "register"
    }
  ],
  "match_type": "all",
  "async": true,
  "fields": ["journey_stage", "updated_at"],
  "sort_by": "updated_at",
  "sort_order": "desc",
  "page": 1,
  "size": 10
}
'@

$segmentSubmit = Invoke-RestMethod -Method POST -Uri "$ProfileService/segments/query" -Headers @{ "X-Actor" = $actor } -ContentType "application/json" -Body $segmentBody
Assert-True ($segmentSubmit.task_id -gt 0) "segment task_id should be returned"

$segmentDetail = Wait-Until -Description "segment task completion" -Script {
  $response = Invoke-RestMethod -Method GET -Uri "$ProfileService/segments/$($segmentSubmit.task_id)" -Headers @{ "X-Actor" = $actor }
  if ($response.status -eq "completed") {
    return $response
  }
  if ($response.status -eq "failed") {
    throw "segment task failed"
  }
  return $null
}

$segmentResults = Invoke-RestMethod -Method GET -Uri "$ProfileService/segments/$($segmentSubmit.task_id)/results?page=1&size=10" -Headers @{ "X-Actor" = $actor }
$segmentExport = Invoke-WebRequest -Method GET -Uri "$ProfileService/segments/$($segmentSubmit.task_id)/export.csv" -Headers @{ "X-Actor" = $actor } -UseBasicParsing

Assert-True ($segmentResults.total -ge 1) "segment results should not be empty"
Assert-True ($segmentExport.StatusCode -eq 200) "segment export should succeed"

$rebuildBody = '{"user_ids":[' + $userId + '],"async":true}'
$rebuildSubmit = Invoke-RestMethod -Method POST -Uri "$ProfileService/profiles/rebuild" -Headers @{ "X-Actor" = $actor } -ContentType "application/json" -Body $rebuildBody
Assert-True ($rebuildSubmit.task_id -gt 0) "rebuild task_id should be returned"

$rebuildDetail = Wait-Until -Description "profile rebuild completion" -Script {
  $response = Invoke-RestMethod -Method GET -Uri "$ProfileService/profiles/rebuild/tasks/$($rebuildSubmit.task_id)" -Headers @{ "X-Actor" = $actor }
  if ($response.status -eq "completed") {
    return $response
  }
  if ($response.status -eq "failed" -or $response.status -eq "cancelled") {
    throw "profile rebuild task ended with status $($response.status)"
  }
  return $null
}

$rebuildItems = Invoke-RestMethod -Method GET -Uri "$ProfileService/profiles/rebuild/tasks/$($rebuildSubmit.task_id)/items?page=1&size=10" -Headers @{ "X-Actor" = $actor }
$rebuildExport = Invoke-WebRequest -Method GET -Uri "$ProfileService/profiles/rebuild/tasks/$($rebuildSubmit.task_id)/export.csv" -Headers @{ "X-Actor" = $actor } -UseBasicParsing
$rebuildStats = Invoke-RestMethod -Method GET -Uri "$ProfileService/profiles/rebuild/stats" -Headers @{ "X-Actor" = $actor }

Assert-True ($rebuildDetail.succeeded -ge 1) "profile rebuild should rebuild at least one user"
Assert-True ($rebuildItems.total -ge 1) "profile rebuild items should not be empty"
Assert-True ($rebuildExport.StatusCode -eq 200) "profile rebuild export should succeed"
Assert-True ($rebuildStats.total_tasks -ge 1) "profile rebuild stats should be available"

$metricsAfter = Get-Metrics -BaseUrl $ProfileService

$segmentCreatedBefore = Get-MetricValue -Metrics $metricsBefore -Name "segment_tasks_created_total"
$segmentClaimedBefore = Get-MetricValue -Metrics $metricsBefore -Name "segment_tasks_claimed_total"
$segmentCompletedBefore = Get-MetricValue -Metrics $metricsBefore -Name "segment_tasks_completed_total"
$segmentHitsBefore = Get-MetricValue -Metrics $metricsBefore -Name "segment_query_hits_total"
$rebuildCreatedBefore = Get-MetricValue -Metrics $metricsBefore -Name "profile_rebuild_tasks_created_total"
$rebuildClaimedBefore = Get-MetricValue -Metrics $metricsBefore -Name "profile_rebuild_tasks_claimed_total"
$rebuildCompletedBefore = Get-MetricValue -Metrics $metricsBefore -Name "profile_rebuild_tasks_completed_total"
$rebuildItemsSuccessBefore = Get-MetricValue -Metrics $metricsBefore -Name "profile_rebuild_items_success_total"

$segmentCreatedAfter = Get-MetricValue -Metrics $metricsAfter -Name "segment_tasks_created_total"
$segmentClaimedAfter = Get-MetricValue -Metrics $metricsAfter -Name "segment_tasks_claimed_total"
$segmentCompletedAfter = Get-MetricValue -Metrics $metricsAfter -Name "segment_tasks_completed_total"
$segmentHitsAfter = Get-MetricValue -Metrics $metricsAfter -Name "segment_query_hits_total"
$rebuildCreatedAfter = Get-MetricValue -Metrics $metricsAfter -Name "profile_rebuild_tasks_created_total"
$rebuildClaimedAfter = Get-MetricValue -Metrics $metricsAfter -Name "profile_rebuild_tasks_claimed_total"
$rebuildCompletedAfter = Get-MetricValue -Metrics $metricsAfter -Name "profile_rebuild_tasks_completed_total"
$rebuildItemsSuccessAfter = Get-MetricValue -Metrics $metricsAfter -Name "profile_rebuild_items_success_total"

Assert-True ($segmentCreatedAfter -ge ($segmentCreatedBefore + 1)) "segment_tasks_created_total should increase"
Assert-True ($segmentClaimedAfter -ge ($segmentClaimedBefore + 1)) "segment_tasks_claimed_total should increase"
Assert-True ($segmentCompletedAfter -ge ($segmentCompletedBefore + 1)) "segment_tasks_completed_total should increase"
Assert-True ($segmentHitsAfter -ge ($segmentHitsBefore + 1)) "segment_query_hits_total should increase"
Assert-True ($rebuildCreatedAfter -ge ($rebuildCreatedBefore + 1)) "profile_rebuild_tasks_created_total should increase"
Assert-True ($rebuildClaimedAfter -ge ($rebuildClaimedBefore + 1)) "profile_rebuild_tasks_claimed_total should increase"
Assert-True ($rebuildCompletedAfter -ge ($rebuildCompletedBefore + 1)) "profile_rebuild_tasks_completed_total should increase"
Assert-True ($rebuildItemsSuccessAfter -ge ($rebuildItemsSuccessBefore + 1)) "profile_rebuild_items_success_total should increase"

[pscustomobject]@{
  passed = $true
  checked_at = Get-Date
  seeded_user_id = $userId
  seeded_phone = $phone
  segment_task_id = [int64]$segmentSubmit.task_id
  rebuild_task_id = [int64]$rebuildSubmit.task_id
  profile_journey_stage = [string]$profileReady.journey_stage
  segment_total = [int]$segmentResults.total
  rebuild_succeeded = [int]$rebuildDetail.succeeded
  metrics_delta = [pscustomobject]@{
    segment_tasks_created_total = ($segmentCreatedAfter - $segmentCreatedBefore)
    segment_tasks_claimed_total = ($segmentClaimedAfter - $segmentClaimedBefore)
    segment_tasks_completed_total = ($segmentCompletedAfter - $segmentCompletedBefore)
    segment_query_hits_total = ($segmentHitsAfter - $segmentHitsBefore)
    profile_rebuild_tasks_created_total = ($rebuildCreatedAfter - $rebuildCreatedBefore)
    profile_rebuild_tasks_claimed_total = ($rebuildClaimedAfter - $rebuildClaimedBefore)
    profile_rebuild_tasks_completed_total = ($rebuildCompletedAfter - $rebuildCompletedBefore)
    profile_rebuild_items_success_total = ($rebuildItemsSuccessAfter - $rebuildItemsSuccessBefore)
  }
} | ConvertTo-Json -Depth 8
