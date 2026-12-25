# Release readiness

FindingTrail is an early-stage security workspace. The following checks are recommended before publishing a version such as `v0.1.0`. A checked item should represent actual verification, not an aspirational claim.

## Before tagging

- [ ] Confirm that repository content may be distributed and third-party notices are preserved.
- [ ] Review tracked files and history for secrets, private domains, customer data, and internal artifacts; resolve any discovered issue before publishing.
- [ ] Run backend unit tests and vet, PostgreSQL integration checks, and frontend tests/build.
- [ ] Run authentication smoke tests and authorization checks against disposable local accounts.
- [ ] Verify installation from a fresh clone on a supported Docker environment.
- [ ] Check the key UI workflows and collect sanitized screenshots using fictional data.
- [ ] Review dependencies and any known advisories.
- [ ] Confirm the README accurately describes functional scope and limitations.
- [ ] Enable a private vulnerability disclosure channel if supported.
- [ ] Review and finalize the changelog and release notes.

## Publishing

After the checks pass, create a version tag and a GitHub release from the reviewed commit. Include installation steps, known limitations, breaking changes, and migration requirements. Do not publish a release as production-ready until the necessary deployment hardening and review are complete.

## Community

Use real project feedback to prioritize issues and improvements. Invite security practitioners and developers to try the tool with a safe demo dataset. Track authentic contributions and adoption, not artificial stars or download counts.
