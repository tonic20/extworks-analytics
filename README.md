# Extworks Analytics

Built by [Anton Kopylov](https://www.kopylov.net/)

Self-hosted product analytics for browser extensions and websites. Track the steps people take, see where a task fails and measure how often they come back to do it again.

[Try the demo](#try-the-demo) · [Run locally](#run-locally) · [Connect a project](docs/sdk.md) · [Deploy](docs/production.md) · [MIT license](LICENSE)

![Overview of a sample task board with a three-step funnel and activity over time](web/landing/images/overview.png)

## Why I built it

GA4 helped me understand how visitors found my sites. After a release, I had different questions. Did anyone use the new feature? Did more people finish the task? Did they come back a week later?

I wanted to answer those questions across several projects without running a large analytics platform. Extworks runs as one Go process and a PostgreSQL database. One owner can manage multiple projects, change their event definitions and rotate keys from the dashboard.

## Try the demo

With Node.js 24 and npm, run these commands from the repository root.

```sh
npm ci --prefix web
npm --prefix web run demo
```

Open `web/dashboard/demo/index.html` in a browser. The demo works offline with synthetic data. It requires no database or account.

In **Sample Board**, follow a task from opening to editing to saving. The biggest drop happens between editing and saving. Open **Journeys** to inspect an attempt, then check **Retention** to see how many browser profiles saved another task exactly seven days after their first save.

| Report | Question it answers |
| --- | --- |
| Overview | How often does the task succeed, and how is that changing? |
| Events | How many attempts use a particular feature? |
| Funnels | At which step do people stop? |
| Journeys | Which events led up to an error or a successful outcome? |
| Versions | Did completion or error rates change after an extension update? |
| Retention | How many profiles reach the goal daily, weekly or monthly, and when do they return? |

![Daily, weekly and monthly active profiles and return cohorts for the sample board](web/landing/images/retention.png)

## Run locally

Use Go, Node.js 24, npm, Docker and OpenSSL. The [toolchain](mise.toml) pins the Go and Node.js versions. This example starts a disposable PostgreSQL 19 database on a local port. Run the commands in one shell.

```sh
npm ci --prefix web
npm --prefix web run build
go build -o analytics ./cmd/analytics

export POSTGRES_PASSWORD="$(openssl rand -hex 24)"
docker run --detach --rm --name analytics-dev \
  --publish 127.0.0.1:55432:5432 --env POSTGRES_PASSWORD \
  --env POSTGRES_DB=analytics postgres:19.0-trixie
for i in $(seq 1 30); do
  docker exec analytics-dev pg_isready -h 127.0.0.1 -U postgres -d analytics && break
  sleep 1
done

export DATABASE_URL="postgres://postgres:$POSTGRES_PASSWORD@127.0.0.1:55432/analytics?sslmode=disable"
export OWNER_TOKEN="$(openssl rand -hex 32)"
./analytics migrate
./analytics status
```

In a private terminal, use `printenv OWNER_TOKEN` to copy the local login key. Keep it out of logs, client code and Git. Start the server in the same shell.

```sh
./analytics serve
```

Open [the dashboard](http://127.0.0.1:8080/admin/) and sign in with that key. The live dashboard starts empty.

The home page and dashboard sidebar link to two public references. Open **API docs** (`/api-docs`) to browse the [OpenAPI specification](internal/admin/openapi.yaml) in Swagger UI or download it as YAML. Open **MCP docs** (`/mcp-docs`) to search the [MCP tool catalog](docs/mcp.md#browse-the-tool-catalog) or download it as JSON.

1. On the **Projects** page, enter a name and a project ID such as `sample-board`. Select **Extension** and clear **Website**.
2. Under **Funnel steps**, enter `started` and `completed` on separate lines. Click **Create project** and copy the public write key.
3. Follow the [synthetic request example](docs/backend.md#send-a-synthetic-request) to send a first event, or connect the [browser SDK](sdk/README.md).
4. Open **View reports** and select **Today**. Visible reports check for new events every five seconds.

Websites, extensions and backends all use `POST /v1/events`. Send the public write key or server key in `Authorization: Bearer <key>` and omit `project` from the JSON body. When upgrading, follow the [client migration notes](docs/sdk.md#access-and-keys).

Backends can also [measure active accounts and MCP tool calls](docs/backend.md#account-activity-and-mcp-calls) and read daily totals with a separate project report key.

Stop the server with Ctrl+C. Run `docker stop analytics-dev` to remove the disposable database and its data. For persistent storage, use the [deployment guide](docs/production.md).

## How it works

- **Collector and reports** — Go and Echo serve the event API, owner dashboard and static assets. PostgreSQL stores project settings, events and sessions. Goose manages schema changes and River runs background jobs.
- **Dashboard** — Vue 3, TypeScript and Apache ECharts. Vite builds the dashboard, login screen and landing page before Go embeds them in the binary.
- **Browser SDK** — A [TypeScript client](sdk) with no runtime dependencies. Configure the event names, allowed origins and optional properties for each project.

Each attempt has a flow ID. Retention uses a separate random ID scoped to a browser profile or extension installation within one project. One person can have several profiles. Unlinked attempts still contribute to funnels. Keep personal information, URLs and user content out of events.

Read about [report definitions](docs/product-analytics.md), [event validation](docs/backend.md#wire-contract) and [project configuration](docs/sdk.md).

## Agent access

The optional [MCP server](docs/mcp.md#connecting-an-agent) lets agents query reports and retained observations, create projects and propose settings changes. It is off by default. After migrating, start the local service with `MCP_AUTH=token MCP_URL=http://127.0.0.1:8080/mcp ./analytics serve`. Open **Manage projects → Agent access** to issue a scoped credential. Keep the owner login key out of agent configuration.

## Development

Review [mise.toml](mise.toml), install [mise](https://mise.jdx.dev/) and start Docker. The test suite creates its own PostgreSQL database.

```sh
mise trust
mise install
mise run setup
mise run check
```

Use `npm --prefix web run dev` for frontend work. See the [quality guide](docs/quality.md) for security scans, browser tests and local benchmarks.

## License

Extworks Analytics is available under the [MIT License](LICENSE). Bundled libraries and fonts retain their [third-party licenses](web/dashboard/THIRD_PARTY_NOTICES.txt).
