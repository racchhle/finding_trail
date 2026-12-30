"""Offline post-processing of the base-page headers retained by FindingTrail."""
import json
from pathlib import Path
import subprocess
import sys
import tempfile
from urllib.parse import urlsplit


def entry(page):
    headers = [{"name": name, "value": value}
               for name, values in page["headers"].items() for value in values]
    # Header rules distinguish empty responses. Preserve that bit without retaining body content.
    marker = "x" if page["hasBody"] else ""
    return {
        "startedDateTime": "2000-01-01T00:00:00Z", "time": 0,
        "request": {"method": "GET", "url": page["url"], "httpVersion": "HTTP/1.1",
                    "headers": [], "cookies": [], "queryString": [], "headersSize": -1, "bodySize": 0},
        "response": {"status": page["status"], "statusText": "", "httpVersion": "HTTP/1.1",
                     "cookies": [], "headers": headers, "redirectURL": "", "headersSize": -1,
                     "bodySize": len(marker), "content": {"size": len(marker), "text": marker, "mimeType": next(iter(page["headers"].get("Content-Type", [])), "")}},
        "cache": {}, "timings": {"send": 0, "wait": 0, "receive": 0}
    }


def analyze(pages, work):
    archive = {"log": {"version": "1.2", "creator": {"name": "FindingTrail", "version": "1"},
                       "entries": [entry(page) for page in pages]}}
    (work / "input.har").write_text(json.dumps(archive))
    plan = {"env": {"contexts": [{"name": "baseline", "urls": sorted({
                urlsplit(p["url"]).scheme + "://" + urlsplit(p["url"]).netloc for p in pages})}],
                "parameters": {"failOnError": True}},
            "jobs": [
                {"type": "import", "parameters": {"type": "har", "fileName": str(work / "input.har"),
                                                   "sendRequests": False}},
                {"type": "passiveScan-wait"},
                {"type": "report", "parameters": {"template": "traditional-json",
                                                   "reportDir": str(work), "reportFile": "report.json"}}
            ]}
    (work / "plan.yaml").write_text(json.dumps(plan))
    subprocess.run(["/zap/zap.sh", "-silent", "-cmd", "-dir", str(work / "home"), "-autorun",
                    str(work / "plan.yaml")], check=True, stdout=subprocess.DEVNULL, timeout=180)
    report = json.loads((work / "report.json").read_text())
    labels = {"10021": "X-Content-Type-Options", "10035": "Strict-Transport-Security"}
    alerts = set()
    for site in report["site"]:
        for alert in site["alerts"]:
            label = labels.get(str(alert["pluginid"]))
            if label:
                for instance in alert["instances"]:
                    alerts.add((instance["uri"], label))
    summary = f"ZAP pasif: {len(pages)} halaman diperiksa, {len(alerts)} peringatan header."
    return "\n".join([summary, *(f"{uri} — {label}" for uri, label in sorted(alerts))])


if __name__ == "__main__":
    pages = json.load(sys.stdin)
    if pages:
        with tempfile.TemporaryDirectory(prefix="findingtrail-zap-") as directory:
            print(analyze(pages, Path(directory)))
    else:
        print("ZAP pasif: tidak ada respons halaman dasar untuk diperiksa.")
