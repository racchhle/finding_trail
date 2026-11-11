# M5 - Project summary and PDF reports

M5 adds project summaries and authenticated PDF export to the existing Go backend. No schema migration or PDF service is needed. The runtime embeds Go fonts and does not fetch images, links, templates, or fonts from external hosts.

## Access and endpoints

- `GET /api/projects/:projectID/summary`: project members. SQL filters developer counts to their assigned non-draft findings. All members can already view project scope. Counts by status include false positives; counts by severity exclude false positives and include draft/closed findings.
- `GET /api/projects/:projectID/findings/:findingID/report-evidence`: pentesters only, existing pagination (default 50, max 100). Metadata only; no evidence text/image in the selector response.
- `POST /api/projects/:projectID/reports/pdf`: pentesters only. Strict JSON `{findingIds: string[], evidenceIds: string[], reviewed: true}`; unique UUIDs, maximum 50 of each. Empty findings produces a scope-only report. No implicit evidence selection. Evidence must belong to a selected finding in that project; unavailable selections return 404.

The complete snapshot is read in a read-only, repeatable-read transaction after checking current membership. The API checks pentester membership again after rendering. Successful responses use `application/pdf`, attachment disposition, `Cache-Control: no-store`, and `nosniff`. Output exists in memory only, with no public link or server-side stored PDF. The browser downloads through the bearer-authenticated API; tokens never enter URLs.

## Contents and bounds

Each PDF contains all project scope, counts for selected findings, finding details and source/catalog/final rating provenance, current assignment/criteria, closure time, validation and full remediation/retest history. History includes its recorded criteria snapshots and request IDs. Selected evidence text and PNG screenshots are included; unselected evidence metadata/content/images are absent. Drafts are explicitly unvalidated. False positives are excluded from severity counts. Report timestamps use WIB.

Limits reject the whole export rather than silently truncate: 500 scope assets, 400,000 bytes of serialized snapshot text/metadata, 1,000 history entries, 10 MiB selected image bytes, 12 million decoded image pixels total, existing per-image maximum 4 million pixels/4096 per side, 150 pages, 25 MiB PDF, 12-second request context. Two exports can run per API process; a further export gets 429 and can retry. Larger projects require a future filtered scope/export workflow. Fonts support common Latin text; unavailable characters are shown explicitly as `[U+XXXX]` with a report note. Body text wraps long unbroken URLs/payloads.

## UI

Open **Ringkasan** to inspect counts; refresh on demand. Open **Laporan PDF** as project pentester, choose findings, load and explicitly choose evidence for each, acknowledge content review, and download. Deselecting a finding removes its selected evidence. No finding or evidence is selected by default. The PDF summarizes the current database snapshot, rather than trusting browser-supplied descriptions or ratings. Review personal data before sharing downloaded reports.
