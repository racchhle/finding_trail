# M3: Nuclei JSONL import

Approved scope: product-brief.md, milestone M3. Build on the existing project authorization, draft finding and evidence-review flows.

## Behavior

Pentester uploads a UTF-8 Nuclei JSONL report (2 MiB, 1000 nonempty records, 128 KiB per line). Preview shows physical line numbers, template/name, reported target, source severity, candidate assets, duplicates and individual malformed-line errors. Blank lines and UTF-8 BOM/CRLF are supported. A malformed record does not hide valid records. Whole-file size/encoding/count limits reject the file.

Scope matching is local and deterministic: exact normalized host/IP; explicit subdomains only; port constraints; API scheme/host/effective port and path-prefix boundary; additional asset path restrictions. No DNS lookup, scan, remote template fetch or target requests. Unknown ports cannot satisfy a port restriction. Several environments/assets matching a target require an explicit choice. Preview is limited to 10000 assets and 20 candidates per result; excess ambiguity becomes a row error instead of an unbounded response. Nested encoded traversal/separators require manual review. Scope asset values are bounded to 2000 bytes. Unmatched rows remain visible and disabled until scope is corrected and the file previewed again.

Commit reparses the original content server-side and rechecks current project scope. Client sends selected line numbers, matching asset IDs, final draft severity and a review acknowledgement; max 100 selections per commit. Unknown source severity requires an explicit final severity. Source severity, source endpoint and template ID remain separate from editable pentester fields. Imports create Draft only, without invented impact, VRT mapping, developer assignment or reviewed evidence. Raw request/response, extracted values, template source and unneeded output fields are not persisted. All imported display fields are redacted before persistence; original report stays only in request/browser memory.

Deduplication is per project using a unique fingerprint of template ID, protocol type, matcher/extractor, reported target and port, excluding timestamps and request/response. Unique DB constraint plus a project transaction lock prevent concurrent duplicate drafts. Re-imported results return their existing finding IDs without overwriting any subsequent pentester edits. Same-file partial selections can be committed later. Separate projects do not share deduplication state.

## Contract and implementation

POST /api/projects/:projectID/imports/preview {content} -> {fileHash,items:[line,templateId,title,endpoint,sourceSeverity,severity,description,recommendation,fingerprint,error,duplicateOfLine,candidates,existingFindingId],...}. Preview is stateless and writes no staging rows.
POST /api/projects/:projectID/imports {content,selections:[{line,assetId,severity}],reviewed:true} -> {created,skipped,items:[line,findingId,created]}. Commit is atomic; a forged/invalid/unmatched selection fails without partial drafts. Inaccessible projects return 404; developer requests return 403.

Migration 002 is additive: source fields on findings plus nuclei_results with project/fingerprint uniqueness and finding reference. Preserve existing Keycloak, projects, findings and evidence. Vue adds a pentester-only Imports tab, upload/preview and explicit selected-row commit, with links to draft findings. No extra runtime dependency.

## Verification

Parser/scope unit tests; database integration for selected import, scope boundaries, malformed records, ambiguity, source provenance, immutable source fields, redaction at rest, repeat/partial/concurrent deduplication, role/project isolation and atomic rollback; Vue typecheck/build; existing login smoke; dependency audit. Browser visual/click testing if connected tooling is available; disclose limits.

Official ResultEvent schema reference: https://pkg.go.dev/github.com/projectdiscovery/nuclei/v3/pkg/output#ResultEvent