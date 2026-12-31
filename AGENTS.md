# Extworks Analytics

- Write all project documentation and source code comments in English. This includes README files, architecture decisions, contributor instructions, tests, configuration comments and examples.
- Keep documentation and examples usable in a standalone public checkout. Use synthetic data and repository-relative links. Do not include production credentials, private deployment details or personal data.
- Use the pinned tools in `mise.toml`. Run `mise run check` before submitting changes. See [quality checks](docs/quality.md) for the security scans and PostgreSQL 19 tests.
- For every product integration, [start the funnel on the user's action](docs/product-analytics.md#when-an-attempt-starts). Record technical milestones and confirmed outcomes separately. Test cancellation and failure before the first milestone.
