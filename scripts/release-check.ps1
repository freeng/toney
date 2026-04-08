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
    $steps += Invoke-Step -Name "load-check" -Script {
      $raw = & "$PSScriptRoot\\load-check.ps1" -MessageService $MessageService -TagService $TagService -ProfileService $ProfileService -Count $LoadCount -TimeoutSeconds $TimeoutSeconds
      $parsed = $raw | ConvertFrom-Json
      Assert-True ($parsed.passed) "load-check should pass"
      return $parsed
    }
  }

  if (-not $SkipReplay) {
    $steps += Invoke-Step -Name "verify-replay" -Script {
      $replayWorker = Start-DedicatedReplayWorker -RepoRoot $repoRoot -Timeout $TimeoutSeconds
      $raw = & "$PSScriptRoot\\verify-replay.ps1" -MessageService $MessageService -TagService $replayWorker.base_url -TimeoutSeconds $TimeoutSeconds
      return ($raw | ConvertFrom-Json)
    }
  }

  $steps += Invoke-Step -Name "ops-report" -Script {
    $raw = & "$PSScriptRoot\\ops-report.ps1" -UserService $UserService -MessageService $MessageService -TagService $TagService -ProfileService $ProfileService
    return ($raw | ConvertFrom-Json)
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
