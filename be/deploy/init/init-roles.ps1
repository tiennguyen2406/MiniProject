$ErrorActionPreference = "Stop"

# Load variables from be/.env if present and not already set in environment
$envFile = Join-Path $PSScriptRoot "..\..\.env"
if (Test-Path $envFile) {
    Get-Content $envFile | ForEach-Object {
        $line = $_.Trim()
        if ($line -and -not $line.StartsWith("#") -and $line -match "^([^=]+)=(.*)$") {
            $k = $matches[1].Trim()
            $v = $matches[2].Trim()
            if (-not [Environment]::GetEnvironmentVariable($k, "Process")) {
                [Environment]::SetEnvironmentVariable($k, $v, "Process")
            }
        }
    }
}

$pgUser    = if ($env:POSTGRES_USER) { $env:POSTGRES_USER } else { "postgres" }
$pgDb      = if ($env:POSTGRES_DB) { $env:POSTGRES_DB } else { "neo_mini" }
$appUser   = if ($env:MINI_APP_USER) { $env:MINI_APP_USER } else { "mini_app" }
$appPass   = $env:MINI_APP_PASSWORD
$relayUser = if ($env:MINI_RELAY_USER) { $env:MINI_RELAY_USER } else { "mini_relay" }
$relayPass = $env:MINI_RELAY_PASSWORD

if (-not $appPass -or -not $relayPass) {
    throw "MINI_APP_PASSWORD and MINI_RELAY_PASSWORD must be set (e.g. in be/.env)"
}

$sql = @"
DO `$`$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '$appUser') THEN
    EXECUTE format('CREATE ROLE %I WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOBYPASSRLS PASSWORD %L', '$appUser', '$appPass');
  ELSE
    EXECUTE format('ALTER ROLE %I WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOBYPASSRLS PASSWORD %L', '$appUser', '$appPass');
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '$relayUser') THEN
    EXECUTE format('CREATE ROLE %I WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT BYPASSRLS PASSWORD %L', '$relayUser', '$relayPass');
  ELSE
    EXECUTE format('ALTER ROLE %I WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT BYPASSRLS PASSWORD %L', '$relayUser', '$relayPass');
  END IF;
END
`$`$;
"@

$sql | docker exec -i neo-mini-postgres psql -v ON_ERROR_STOP=1 -U $pgUser -d $pgDb
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Write-Host "Initialized roles '$appUser' (RLS enforced) and '$relayUser' (BYPASSRLS) in database '$pgDb'."
