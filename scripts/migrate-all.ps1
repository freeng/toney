param(
  [string]$Root = (Resolve-Path "$PSScriptRoot\..").Path
)

Push-Location $Root
try {
  go run ./cmd/migrate -service user-service
  if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

  go run ./cmd/migrate -service message-service
  if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

  go run ./cmd/migrate -service tag-service
  if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

  go run ./cmd/migrate -service profile-service
  if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
}
finally {
  Pop-Location
}
