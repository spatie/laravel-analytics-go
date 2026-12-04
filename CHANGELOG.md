# Changelog

## v0.1.1

- Require Laravel Go v0.2.0 and use its lazy named-cache selector.

## v0.1.0

- Initial Go port of Spatie Laravel Analytics for the GA4 Data API.
- Nine named reports, custom queries, filters, ordering, offset pagination and realtime reports.
- Service-account authentication, serialized response caching, configurable casting and app-scoped Laravel Go registration.
- Explicit client/service/cache replacements and high-level fakes.
- Realtime uses explicit minute ranges and rejects unsupported options. Property switching returns a new client rather than mutating a shared service. Months and years clamp calendar boundaries. Counts and dates are validated rather than silently coerced.
