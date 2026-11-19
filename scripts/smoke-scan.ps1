param([string]$OutputPath="output/scan-measurements.json")
$ErrorActionPreference="Stop"
$fixtureName="findingtrail-fixture-"+[guid]::NewGuid().ToString("N").Substring(0,8)
$workerName="findingtrail-measure-"+[guid]::NewGuid().ToString("N").Substring(0,8)
$projectId=[guid]::NewGuid().ToString()
$jobId=[guid]::NewGuid().ToString()
$actorId=[guid]::NewGuid().ToString()
$fixtureCreated=$false
$workerCreated=$false
$fixtureHost=$fixtureName+".test"
function Invoke-TestSQL([string]$Sql) {
 $result=$Sql | docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -U findingtrail -d findingtrail -tAq
 if($LASTEXITCODE -ne 0){throw "Synthetic scan SQL failed"}
 return $result
}
function Get-ScanStats([string[]]$Containers) {
 $lines=docker stats --no-stream --format '{{json .}}' @Containers
 if($LASTEXITCODE -ne 0){throw "Docker stats failed"}
 return @($lines | ForEach-Object {$_ | ConvertFrom-Json})
}
# This HTTP fixture contains only synthetic text, never real credentials or user data.
$fixtureSource="const http=require('http');http.createServer((req,res)=>{setTimeout(()=>{res.setHeader('X-Content-Type-Options','nosniff');if(req.url.endsWith('/.git/config'))res.end('[core]\\nrepositoryformatversion = 0\\n');else if(req.url.endsWith('/.env'))res.end('DB_PASSWORD=synthetic-fixture-only\\n');else res.end('FindingTrail synthetic fixture');},100);}).listen(8085,'0.0.0.0');"
$encoded=[Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($fixtureSource))
$fixtureCommand="eval(Buffer.from('$encoded','base64').toString())"
try {
 $existingWorker=@(docker compose ps --status running -q scan-worker)
 if($existingWorker.Count -gt 0){throw "Stop the normal scan-worker before running the isolated smoke measurement; resume it afterwards"}
 docker run --rm -d --network finding_trail_default --network-alias $fixtureHost --name $fixtureName node:22-alpine node -e $fixtureCommand | Out-Null
 if($LASTEXITCODE -ne 0){throw "Fixture startup failed"}
 $fixtureCreated=$true
 $metadata=(docker inspect $fixtureName | ConvertFrom-Json)[0]
 $fixtureIp=$metadata.NetworkSettings.Networks.finding_trail_default.IPAddress
 if($fixtureIp -notmatch '^\d+\.\d+\.\d+\.\d+$'){throw "Fixture address unavailable"}
 docker compose run -d --no-deps --name $workerName -e "SCAN_ALLOWED_CIDRS=$fixtureIp/32" scan-worker | Out-Null
 if($LASTEXITCODE -ne 0){throw "Measurement worker startup failed"}
 $workerCreated=$true
 $containers=@(docker compose ps -q postgres keycloak api web)+@($workerName)
 $idle=@(Get-ScanStats $containers)
 Invoke-TestSQL "INSERT INTO projects(id,name) VALUES('$projectId','Synthetic worker measurement');INSERT INTO members(project_id,subject,role) VALUES('$projectId','$actorId','pentester');" | Out-Null
 for($i=1;$i -le 10;$i++){
  $assetId=[guid]::NewGuid().ToString()
  Invoke-TestSQL "INSERT INTO assets(id,project_id,kind,value,environment) VALUES('$assetId','$projectId','api','http://${fixtureHost}:8085/target$i','synthetic-measurement');" | Out-Null
 }
 Invoke-TestSQL "INSERT INTO scan_jobs(id,project_id,actor,targets,profile_id,trigger) SELECT '$jobId','$projectId','$actorId',jsonb_agg(jsonb_build_object('asset',jsonb_build_object('id',id,'kind',kind,'value',value,'environment',environment,'ports',ports,'path',path),'url',value) ORDER BY value),'http-baseline-v1','manual' FROM assets WHERE project_id='$projectId';" | Out-Null
 $samples=@()
 $job=$null
 for($attempt=0;$attempt -lt 30;$attempt++){
  $samples+=[pscustomobject]@{utc=[DateTime]::UtcNow.ToString("o");containers=@(Get-ScanStats $containers)}
  $job=(Invoke-TestSQL "SELECT json_build_object('status',status,'requests',requests,'results',result_count,'reason',reason,'startedAt',started_at,'finishedAt',finished_at,'durationSeconds',extract(epoch FROM finished_at-started_at)) FROM scan_jobs WHERE id='$jobId';") | ConvertFrom-Json
  if($job.status -notin @("queued","running")){break}
 }
 if($job.status -ne "completed" -or $job.requests -ne 40 -or $job.results -ne 20){throw ("Synthetic worker scan failed: "+($job | ConvertTo-Json -Compress))}
 $scheduleId=[guid]::NewGuid().ToString()
 Invoke-TestSQL "INSERT INTO scan_schedules(id,project_id,actor,targets,profile_id,frequency,clock,weekday,enabled,next_run_at) SELECT '$scheduleId',project_id,actor,targets,profile_id,'daily','09:00',0,true,now()-interval '1 day' FROM scan_jobs WHERE id='$jobId';" | Out-Null
 $scheduled=$null
 for($attempt=0;$attempt -lt 30;$attempt++){
  $samples+=[pscustomobject]@{utc=[DateTime]::UtcNow.ToString("o");containers=@(Get-ScanStats $containers)}
  $rawJob=Invoke-TestSQL "SELECT json_build_object('id',id,'status',status,'requests',requests,'results',result_count,'reason',reason,'durationSeconds',extract(epoch FROM finished_at-started_at)) FROM scan_jobs WHERE schedule_id='$scheduleId' ORDER BY created_at DESC LIMIT 1;"
  if($rawJob){$scheduled=$rawJob | ConvertFrom-Json}
  if($scheduled -and $scheduled.status -notin @("queued","running")){break}
 }
 if(-not $scheduled -or $scheduled.status -ne "completed" -or $scheduled.results -ne 20){throw "Scheduled worker scan did not complete"}
 $duplicateCount=Invoke-TestSQL "SELECT count(*) FROM findings WHERE project_id='$projectId';"
 $newScheduled=Invoke-TestSQL "SELECT count(*) FROM scan_results WHERE scan_id='$($scheduled.id)' AND created;"
 if([int]$duplicateCount -ne 20 -or [int]$newScheduled -ne 0){throw "Scheduled scan duplicated or overwrote findings"}
 $report=[pscustomobject]@{measuredAtUtc=[DateTime]::UtcNow.ToString("o");note="Synthetic local fixture: 10 targets, 4 bundled templates, one active worker, 5 requests/second. Not a production capacity benchmark.";worker=$workerName;idle=$idle;samples=$samples;job=$job;scheduled=$scheduled}
 $absoluteOutput=[IO.Path]::GetFullPath((Join-Path $PWD $OutputPath))
 $workspacePath=[IO.Path]::GetFullPath($PWD.Path).TrimEnd('\')+'\'
 if(-not $absoluteOutput.StartsWith($workspacePath,[StringComparison]::OrdinalIgnoreCase)){throw "Output must remain inside workspace"}
 New-Item -ItemType Directory -Force ([IO.Path]::GetDirectoryName($absoluteOutput)) | Out-Null
 [IO.File]::WriteAllText($absoluteOutput,($report | ConvertTo-Json -Depth 10))
 $successMessage=("PASS: actual worker manual + scheduled repeat, 10 targets, 40 requests/run, 20 drafts without duplication, manual duration "+$job.durationSeconds+" seconds; saved "+$OutputPath)
} finally {
 if($workerCreated){docker rm -f $workerName | Out-Null}
 try {Invoke-TestSQL "DELETE FROM projects WHERE id='$projectId';" | Out-Null} finally {if($fixtureCreated){docker rm -f $fixtureName | Out-Null}}
}

Write-Output $successMessage
