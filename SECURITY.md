# Security policy

FindingTrail is in early development. Security fixes are intended for the latest development version on `main`; there is no supported release series or guaranteed response-time SLA yet.

## Reporting a vulnerability

Please use [GitHub's private vulnerability reporting](https://github.com/racchhle/finding_trail/security/advisories/new) if the feature is available. If it is unavailable, request a private reporting channel from the maintainer. Any public issue requesting contact must contain no vulnerability details, credentials, sensitive evidence, or affected third-party identities.

Include, through a private channel:

- A short description and affected version or commit.
- The impact and conditions required.
- Minimal reproducible steps using a disposable, authorized test environment.
- Suggested fixes or mitigations, if known.

Do not include real credentials, personal data, customer findings, or unnecessary sensitive artifacts. Please allow time for investigation and remediation before public disclosure. Acknowledgement, timelines, and credit depend on the issue and maintainer availability.

## Safe operation

Only assess systems you own or have explicit authorization to test. The default Docker Compose stack is local development only. Replace example passwords, keep secrets outside Git, and do not expose the development services publicly. Review the scope, privacy, data retention, authentication, and deployment requirements before production use. Security observations and automated checks require independent human validation.
