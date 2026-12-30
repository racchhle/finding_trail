# Run from the repository root with Docker Desktop using Linux containers.
[CmdletBinding()]
param([ValidateRange(1,20)][int]$Repetitions=3)
$ErrorActionPreference='Stop'
function Invoke-Docker {
    & docker @args
    if ($LASTEXITCODE -ne 0) { throw "Docker command failed ($LASTEXITCODE): $($args[0])" }
}
$repo=(Resolve-Path "$PSScriptRoot/..").Path
Push-Location $repo
$tag='findingtrail-load-'+[guid]::NewGuid().ToString('N').Substring(0,10)
$network=$tag+'-net'
$db=$tag+'-db'
$volume=$tag+'-bin'
$image='findingtrail-load-test:local'
$results=@()
$queueSQL=@'
SELECT json_build_object(
 'queued',count(*) FILTER(WHERE status='queued'),
 'running',count(*) FILTER(WHERE status='running'),
 'oldestQueuedSeconds',extract(epoch FROM now()-min(created_at) FILTER(WHERE status='queued')),
 'last7Days', (SELECT coalesce(json_agg(t),'[]') FROM (
 SELECT trigger,count(*) AS started,
 percentile_cont(0.5) WITHIN GROUP(ORDER BY extract(epoch FROM started_at-created_at)) AS queue_p50_seconds,
 percentile_cont(0.95) WITHIN GROUP(ORDER BY extract(epoch FROM started_at-created_at)) AS queue_p95_seconds,
 count(finished_at) AS finished,
 percentile_cont(0.5) WITHIN GROUP(ORDER BY extract(epoch FROM finished_at-started_at)) AS runtime_p50_seconds
 FROM scan_jobs WHERE started_at>=now()-interval '7 days' GROUP BY trigger ORDER BY trigger) t))
FROM scan_jobs
'@
function Get-QueueSnapshot {
    $json=Invoke-Docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -U findingtrail -d findingtrail -At -c $queueSQL
    [pscustomobject]@{utc=[DateTime]::UtcNow.ToString('o');data=(($json -join ' ')|ConvertFrom-Json)}
}
$workloads=[ordered]@{
    discovery='TestPassiveInventorySources'
    dns='TestInventoryDNSResolution'
    ports='TestPortReportsInventory'
    urls='TestInventoryURLWorkflow'
    imports='TestImportedWebReportsReviewAndDedup'
    dashboard='TestRiskDashboardAndSourceRefresh'
    scan='TestRealScanAssetMapWithoutFindings'
}
# Measure the precompiled fixture inside the same cgroup as its child processes.
$measure=@'
set -eu
cpu() { awk '/^usage_usec / {print $2}' /sys/fs/cgroup/cpu.stat; }
start_cpu=$(cpu)
start_ns=$(date +%s%N)
if ! /bench/workspace.test -test.v -test.run "^$1$" -test.count=1 -test.timeout=2m >/tmp/trial.log 2>&1; then
    cat /tmp/trial.log >&2
    exit 1
fi
grep -Fq -- "--- PASS: $1 (" /tmp/trial.log
end_ns=$(date +%s%N)
end_cpu=$(cpu)
echo "$((end_ns-start_ns)) $((end_cpu-start_cpu)) $(cat /sys/fs/cgroup/memory.peak)"
'@
$encoded=[Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($measure.Replace("`r",'')))
try {
    Invoke-Docker build -q -f api/Worker.Dockerfile --target test -t $image api | Out-Null
    Invoke-Docker volume create $volume | Out-Null
    $sourceMount="type=bind,source=$repo/api,target=/app,readonly"
    $binMount="type=volume,source=$volume,target=/bench"
    Invoke-Docker run --rm --mount $sourceMount --mount $binMount -w /app $image go test -c -tags 'integration,scanreal' -o /bench/workspace.test ./internal/workspace
    Invoke-Docker network create --internal $network | Out-Null
    Invoke-Docker run -d --rm --network $network --name $db --tmpfs /var/lib/postgresql/data -e POSTGRES_HOST_AUTH_METHOD=trust postgres:17-alpine | Out-Null
    $ready=$false
    for($attempt=0;$attempt -lt 30;$attempt++){
        docker exec $db pg_isready -h 127.0.0.1 -U postgres | Out-Null
        if($LASTEXITCODE -eq 0){$ready=$true;break}
        Start-Sleep -Seconds 1
    }
    if(!$ready){throw 'Temporary PostgreSQL is unavailable'}
    $run=@('run','--rm','--network',$network,'--cpus','1','--memory','1g','--mount',$sourceMount,'--mount',($binMount+',readonly'),'-w','/app','-e',"PGHOST=$db",'-e','PGUSER=postgres','-e','PGDATABASE=postgres','-e','PGSSLMODE=disable',$image)
    Invoke-Docker @run /bench/workspace.test '-test.run=^TestInventoryDNSResolution$' | Out-Null
    $before=Get-QueueSnapshot
    foreach($name in $workloads.Keys){
        for($i=1;$i -le $Repetitions;$i++){
            $line=Invoke-Docker @run sh -c "echo $encoded | base64 -d | sh -s -- $($workloads[$name])"
            if($line -notmatch '^(\d+) (\d+) (\d+)$'){throw "Missing cgroup metrics for $name"}
            $seconds=[double]$Matches[1]/1e9
            $cpu=[double]$Matches[2]/1e6
            $results += [pscustomobject]@{workload=$name;test=$workloads[$name];trial=$i;seconds=[math]::Round($seconds,4);cpuSeconds=[math]::Round($cpu,4);meanCpuPercent=[math]::Round(100*$cpu/$seconds,1);peakMiB=[math]::Round([double]$Matches[3]/1MB,2)}
        }
    }
    $after=Get-QueueSnapshot
    $report=[ordered]@{measuredAtUtc=[DateTime]::UtcNow.ToString('o');repetitions=$Repetitions;cpuLimit=1;memoryLimitMiB=1024;queueBefore=$before;queueAfter=$after;trials=$results}
    $dest=Join-Path $repo 'output/workload-measurements.json'
    [IO.File]::WriteAllText($dest,($report|ConvertTo-Json -Depth 8))
    Write-Output "Saved $dest"
} finally {
    if(docker ps -aq --filter "name=^/$db$"){docker rm -f $db | Out-Null}
    docker network ls --format '{{.Name}}' | Where-Object {$_ -eq $network} | ForEach-Object {docker network rm $network | Out-Null}
    docker volume ls --format '{{.Name}}' | Where-Object {$_ -eq $volume} | ForEach-Object {docker volume rm $volume | Out-Null}
    Pop-Location
}
