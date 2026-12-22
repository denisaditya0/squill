<#
.SYNOPSIS
L3 driver-parity check for squill codegen: live introspection through a real
database/sql driver (pgx or lib/pq), linked into a throwaway module.

.DESCRIPTION
Nothing here is committed: the module is generated in the temp directory and
never touches the repository's go.mod. Set SQUILL_LIVE_DSN to a PostgreSQL DSN
(e.g. postgres://postgres:postgres@localhost:55432/squill?sslmode=disable).

.EXAMPLE
$env:SQUILL_LIVE_DSN = 'postgres://postgres:postgres@localhost:55432/squill?sslmode=disable'
./scripts/livecheck.ps1 -Driver pgx
./scripts/livecheck.ps1 -Driver 'lib/pq'
# then diff the two output directories: generated code must be identical.
#>
[CmdletBinding()]
param(
    [ValidateSet("pgx", "lib/pq")][string]$Driver = "pgx",
    [string]$DriverVersion = "",
    [string]$Dialect = "postgresql",
    [string]$Schema = "public",
    [string]$Repo = (Split-Path -Parent $PSScriptRoot),
    [string]$TypesPath
)

$ErrorActionPreference = "Stop"
if (-not $env:SQUILL_LIVE_DSN) {
    throw "set SQUILL_LIVE_DSN to a $Dialect DSN first (env:NAME / file:PATH is for squill-gen, the script takes the secret directly)"
}
$go = (Get-Command go -ErrorAction SilentlyContinue)
if (-not $go) { throw "go toolchain not found" }

$repoFull = (Resolve-Path $Repo).Path
if (-not $TypesPath) { $TypesPath = Join-Path $repoFull "catalog/codegen/$Dialect.json" }
if (-not (Test-Path $TypesPath)) { throw "type map not found: $TypesPath" }

$module = switch ($Driver) {
    "pgx" { "github.com/jackc/pgx/v5" }
    "lib/pq" { "github.com/lib/pq" }
}
# Pinned, not "latest": a livecheck must be reproducible and cannot pick up a
# new third-party version silently.
if (-not $DriverVersion) {
    $DriverVersion = switch ($Driver) { "pgx" { "v5.13.0" } "lib/pq" { "v1.12.3" } }
}
# database/sql driver names differ from module paths: lib/pq registers "postgres".
$driverName = switch ($Driver) {
    "pgx" { "pgx" }
    "lib/pq" { "postgres" }
}
$driverImport = switch ($Driver) { "pgx" { "_ `"github.com/jackc/pgx/v5/stdlib`"" } "lib/pq" { "_ `"github.com/lib/pq`"" } }

$slug = $Driver -replace "[^A-Za-z0-9]+", "-"
# Fresh random directory: predictable temp paths can be pre-created (junction
# attacks) and concurrent runs would delete each other's output.
$dir = Join-Path $env:TEMP ("squill-livecheck-" + $slug + "-" + [IO.Path]::GetRandomFileName())
New-Item -ItemType Directory -Force $dir | Out-Null
$out = Join-Path $dir "out"
$repoPath = $repoFull -replace '\\', '/'
$repoJSON = $repoPath | ConvertTo-Json -Compress

$gomod = @"
module livecheck

go 1.27

require (
	github.com/denisaditya0/squill v0.0.0
	$module $DriverVersion
)

replace github.com/denisaditya0/squill => $repoJSON
"@
Set-Content -Path (Join-Path $dir "go.mod") -Value $gomod -Encoding utf8

$main = @"
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/denisaditya0/squill/gen"
	$driverImport
)

func main() {
	tm, err := gen.LoadTypeMap($($TypesPath | ConvertTo-Json))
	if err != nil {
		fmt.Fprintln(os.Stderr, "type map:", err)
		os.Exit(1)
	}
	cfg := gen.Config{
		Dialect: $($Dialect | ConvertTo-Json),
		Package: "dbschema",
		Out:     $($out | ConvertTo-Json),
		Schema:  []string{$($Schema | ConvertTo-Json)},
		Rows:    true,
		TypeMap: tm,
		Driver:  $($driverName | ConvertTo-Json),
		DSN:     "env:SQUILL_LIVE_DSN",
		Warnf:   func(format string, args ...any) { fmt.Fprintf(os.Stderr, "warning: "+format+"\n", args...) },
	}
	if err := gen.Run(context.Background(), cfg); err != nil {
		fmt.Fprintln(os.Stderr, "gen.Run:", err)
		os.Exit(1)
	}
	fmt.Println("wrote", cfg.Out)
}
"@
Set-Content -Path (Join-Path $dir "main.go") -Value $main -Encoding utf8

Push-Location $dir
try {
    & $go.Source mod tidy
    if ($LASTEXITCODE -ne 0) { throw "go mod tidy failed" }
    & $go.Source run .
    if ($LASTEXITCODE -ne 0) { throw "go run failed" }
} finally {
    Pop-Location
}

if ($Dialect -eq "postgresql") {
    $golden = Join-Path $repoFull "testdata/codegen/golden/schema.go"
    $got = Join-Path $out "schema.go"
    if ((Get-FileHash $golden).Hash -ne (Get-FileHash $got).Hash) {
        Write-Error "generated schema.go differs from $golden (driver: $Driver)"
    } else {
        Write-Host "schema.go matches the golden (driver: $Driver)"
    }
}
Write-Host "livecheck output: $out"
