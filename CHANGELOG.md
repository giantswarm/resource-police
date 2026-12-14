# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Mention the owner of a test cluster older than three days in the report. The new `owners` value maps the name of an `org-<name>` namespace to a Slack user ID.
- Look the owner up in Slack instead of keeping a map. Set `ownerEmailDomain` and `slackLookupToken`. The member with the email address `<name>@<domain>` is mentioned. If there is none, the one active member of the domain whose Slack username, display name or real name equals `<name>` is mentioned instead. The token needs the `users:read.email` and `users:read` scopes. Entries of `owners` win over the lookup.

### Fixed

- CI: push the image to the China registry from `sync-china-registry` (`split-china-push: true`).

## [1.7.0] - 2026-10-27

### Added

- Add `architecture` value for selecting the CPU architecture.

### Fixed

- Fix ARM64 images.

## [1.6.2] - 2026-10-21

### Fixed

- Pull namespace description from `namespace` label instead of `exported_namespace`.

## [1.6.1] - 2026-10-14

### Removed

- Removed `PodSecurityPolicy`.
- Removed `global.podSecurityStandards.enforced` helm value.

### Changed

- Migrate to App Build Suite (ABS) for Helm chart building.

## [1.6.0] - 2025-10-08

### Changed

- Use `gsoci.azurecr.io` as default container registry.

## [1.5.2] - 2025-08-28

### Changed

- Load container image from gsoci.azurecr.io by default

## [1.5.1] - 2024-08-27

### Added

- Add success message if no test clusters are left over

## [1.5.0] - 2024-08-26

### Added

- Show cluster namespace if available in the metric

## [1.4.0] - 2024-04-09

### Added

- Add team label in resources.
- Add support for CAPI clusters.

## [1.3.1] - 2023-11-30

### Fixed

- Delete unused policy exception.

## [1.3.0] - 2023-11-29

### Changed

- Bump to Go 1.21 and newer dependencies
- Switch to `batch/v1` apiVersion for the Cronjob.

### Added

- Add policy exception.

## [1.2.0] - 2022-05-18

### Added

- Add provider label.

## [1.1.1] - 2021-05-03

- Fix the age grouping.
- Add a `--dry-run` flag to simplify testing in development.

## [1.0.0] - 2021-04-12

- Changed the entire data fetching logic to use Prometheus/Cortex (https://giantswarm.grafana.net/) data. [#43](https://github.com/giantswarm/resource-police/pull/43)

## [0.2.5] - 2021-01-14

### Fixed

- Set service account name for cronjob.

## [0.2.4] - 2020-08-07

## [0.2.3] - 2020-08-07

## [0.2.1] - 2020-07-28

### Fixed

- Moved report template to go source file so it can be read when running in a container.

[Unreleased]: https://github.com/giantswarm/resource-police/compare/v1.7.0...HEAD
[1.7.0]: https://github.com/giantswarm/resource-police/compare/v1.6.2...v1.7.0
[1.6.2]: https://github.com/giantswarm/resource-police/compare/v1.6.1...v1.6.2
[1.6.1]: https://github.com/giantswarm/resource-police/compare/v1.6.0...v1.6.1
[1.6.0]: https://github.com/giantswarm/resource-police/compare/v1.5.2...v1.6.0
[1.5.2]: https://github.com/giantswarm/resource-police/compare/v1.5.1...v1.5.2
[1.5.1]: https://github.com/giantswarm/resource-police/compare/v1.5.0...v1.5.1
[1.5.0]: https://github.com/giantswarm/resource-police/compare/v1.4.0...v1.5.0
[1.4.0]: https://github.com/giantswarm/resource-police/compare/v1.3.1...v1.4.0
[1.3.1]: https://github.com/giantswarm/resource-police/compare/v1.3.0...v1.3.1
[1.3.0]: https://github.com/giantswarm/resource-police/compare/v1.2.0...v1.3.0
[1.2.0]: https://github.com/giantswarm/resource-police/compare/v1.1.1...v1.2.0
[1.1.1]: https://github.com/giantswarm/resource-police/compare/v1.0.0...v1.1.1
[1.0.0]: https://github.com/giantswarm/resource-police/compare/v0.2.5...v1.0.0
[0.2.5]: https://github.com/giantswarm/resource-police/compare/v0.2.4...v0.2.5
[0.2.4]: https://github.com/giantswarm/resource-police/compare/v0.2.3...v0.2.4
[0.2.3]: https://github.com/giantswarm/resource-police/compare/v0.2.1...v0.2.3
[0.2.1]: https://github.com/giantswarm/resource-police/compare/v0.0.0...v0.2.1
