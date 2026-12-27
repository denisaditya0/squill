#!/usr/bin/env pwsh

# Preflight for a reviewed release tag. Does not force-push tags or publish the
# GitHub release: after this succeeds, push the tag and dispatch .github/workflows/release.yml.
param (
    [Parameter(Mandatory = $true)]
    [ValidatePattern('^v\d+\.\d+\.\d+$')]
    [string]$Tag,

    [switch]$CreateTag
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

function Invoke-Check([string]$Label, [scriptblock]$Check) {
    Write-Host "==> $Label" -ForegroundColor Cyan
    & $Check
    if ($LASTEXITCODE -ne 0) { throw "$Label failed" }
}

$notes = "docs/release-notes/$Tag.md"
if (-not (Test-Path $notes)) { throw "Missing $notes" }
$bytes = [System.IO.File]::ReadAllBytes((Resolve-Path $notes))
if ($bytes -contains 13) { throw "$notes contains CR; release notes must be LF-only" }
if ($bytes[-1] -ne 10) { throw "$notes needs a trailing newline" }

$dirty = git status --porcelain
if ($dirty) { throw "Working tree is not clean:`n$dirty" }
if ((git rev-parse --abbrev-ref HEAD) -ne 'main') { throw 'Release tags must be cut from main' }
if (git tag --list | Where-Object { $_ -eq $Tag }) { throw "Tag $Tag already exists" }

Invoke-Check 'gofmt' {
    $unformatted = gofmt -l .
    if ($unformatted) { $unformatted; $global:LASTEXITCODE = 1 }
    else { $global:LASTEXITCODE = 0 }
}
Invoke-Check 'go vet' { go vet ./... }
Invoke-Check 'catalog' { go run ./cmd/catalog }
Invoke-Check 'tests' { go test ./... -count=1 }
$env:SQUILL_COVERAGE_FLOOR = '1'
try { Invoke-Check 'coverage floors' { go test . -run TestCoverageFloors -count=1 } }
finally { Remove-Item Env:SQUILL_COVERAGE_FLOOR }

if ($CreateTag) {
    git tag $Tag
    Write-Host "Created $Tag. Push it with: git push origin $Tag" -ForegroundColor Green
    Write-Host 'Then dispatch .github/workflows/release.yml with publish=true to create the GitHub release.' -ForegroundColor Green
} else {
    Write-Host "Preflight passed for $Tag (no tag created; use -CreateTag to create it)." -ForegroundColor Green
}
