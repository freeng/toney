param(
  [string]$Root = (Resolve-Path "$PSScriptRoot\..").Path
)

Push-Location $Root
try {
  Start-Process powershell -ArgumentList "-NoExit", "-Command", "Set-Location '$Root'; go run ./services/user-service/cmd/server"
  Start-Sleep -Seconds 1

  Start-Process powershell -ArgumentList "-NoExit", "-Command", "Set-Location '$Root'; go run ./services/tag-service/cmd/server"
  Start-Sleep -Seconds 1

  Start-Process powershell -ArgumentList "-NoExit", "-Command", "Set-Location '$Root'; go run ./services/profile-service/cmd/server"
  Start-Sleep -Seconds 1

  Start-Process powershell -ArgumentList "-NoExit", "-Command", "Set-Location '$Root'; go run ./services/message-service/cmd/server"
}
finally {
  Pop-Location
}
