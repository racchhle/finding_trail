# M4: Remediation and retest

Source: approved product-brief.md, M4. Preserve Keycloak, source/import provenance, evidence review and existing findings.

## Workflow and authorization

- Existing Draft -> Confirmed / False positive validation remains.
- Assigned developer records a remediation note: Confirmed -> In progress; subsequent notes stay In progress.
- Pentester sets retest criteria while Confirmed/In progress. Developer explicitly acknowledges the current criteria when requesting retest. Each request snapshots criteria and references the latest remediation by the current assignee after any failed retest/reassignment.
- Retest request: In progress -> Ready for retest. Pentester outcome failed -> In progress, passed -> Closed. A new remediation note is required after failure before another request. No reopening/automatic closure.
- Pentester may reassign a Confirmed/In progress finding to a current project developer. Reassignment preserves prior notes and requires a new remediation by the new/current assignee before another retest. Assignment/criteria changes are blocked while a retest is pending and after closure.
- Only the assigned developer records fixes/requests; only a project pentester assigns/sets criteria/records results. Nonmembers and unassigned developers cannot read activity or act via direct URLs. Recheck live membership/assignee while locked.

## Storage and API

Migration 003 adds statuses in_progress, ready_for_retest, closed; workflow_version, retest_criteria, active_retest_id, closed_at; append-only finding_events. Store immutable actor/time/status transitions, remediation references, assignment history, request criteria snapshots and pass/fail observations. Self foreign keys bind requests/results/remediation to the same finding. One verdict per request is enforced by a unique key. False positive remains a separate terminal validation status.

All mutations require expectedVersion from current finding data. Project-then-finding transaction locks, live authorization and optimistic version checks prevent duplicate/stale concurrent actions. No mutation endpoints accept arbitrary status/kind fields. Notes/criteria/reference strings are bounded, reject NUL and redact credential patterns before persistence. References are plain text; no remote requests.

- PUT .../findings/:findingID/assignment {expectedVersion,assignedTo,note}
- PUT .../findings/:findingID/retest-criteria {expectedVersion,criteria}
- POST .../findings/:findingID/remediations {expectedVersion,note,reference}
- POST .../findings/:findingID/retest-requests {expectedVersion,note,criteriaAccepted:true}
- POST .../findings/:findingID/retests {expectedVersion,requestId,outcome:passed|failed,note}
- GET .../findings/:findingID/activity?limit=50&offset=0 -> {items,hasMore}, newest first

Existing GET finding adds workflowVersion, retestCriteria, activeRetestId and closedAt. Mutation returns event ID, finding ID, new status/version/active request. 400 invalid input, 403 role, 404 inaccessible, 409 stale version/invalid transition. Mutations are not automatically retried.

## UI and verification

Finding detail shows current criteria, role-specific actions, assignment controls and paginated activity with immutable request/result criteria. Pending/closed states disable conflicting actions. Keep existing evidence read-only after validation; textual retest observations use the same server redaction. M5 reporting is separate.

Acceptance: a confirmed synthetic finding receives fix 1, fails retest, receives fix 2, then passes and closes. Both results, request criteria and remediation notes remain readable by authorized users. Verify role/assignment/project isolation, invalid transitions, fresh-fix requirement, criteria acknowledgement, stale/duplicate concurrent actions, source preservation, migration from empty/existing schemas, frontend policy/tests/build, existing Keycloak smoke and dependency checks. Disclose browser-testing limitations.