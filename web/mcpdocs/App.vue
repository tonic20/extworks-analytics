<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue'
import { Cable, ChevronDown, Download, Search } from '@lucide/vue'

type Parameter = {
  type?: string | string[]
  enum?: (number | string)[]
  description?: string
  minimum?: number
  maximum?: number
}
type Tool = {
  name: string
  description: string
  annotations: { readOnlyHint: boolean; destructiveHint: boolean; idempotentHint: boolean }
  scopes?: string[]
  scopesByOperation?: Record<string, string[]>
  extraScopes?: Record<string, string>
  inputSchema: { properties?: Record<string, Parameter>; required?: string[] }
  outputSchema: object
  example: { arguments: object; data: unknown }
}
type Catalog = {
  serverInfo: { name: string; version: string }
  protocolVersion: string
  instructions: string
  tools: Tool[]
}

const props = defineProps<{ mode: string; endpoint: string }>()
const usesToken = computed(() => props.mode === 'token' || props.mode === 'example')
const catalog = shallowRef<Catalog>()
const error = ref('')
const query = ref('')
const visible = computed(() => {
  const search = query.value.trim().toLowerCase()
  return (catalog.value?.tools ?? []).filter((tool) =>
    [
      tool.name,
      tool.description,
      ...(tool.scopes ?? []),
      ...Object.values(tool.extraScopes ?? {}),
      ...Object.values(tool.scopesByOperation ?? {}).flat(),
    ].some((value) => value.toLowerCase().includes(search)),
  )
})
const json = (value: unknown) => JSON.stringify(value, null, 2)
const claudeConfig = computed(() =>
  json({
    mcpServers: {
      extworks: {
        type: 'http',
        url: props.endpoint,
        headers: { Authorization: 'Bearer ${EXTWORKS_MCP_TOKEN}' },
      },
    },
  }),
)

function constraint(field: Parameter) {
  if (field.enum) return field.enum.join(' · ')
  const parts = [
    field.type,
    field.minimum != null ? 'min ' + field.minimum : '',
    field.maximum != null ? 'max ' + field.maximum : '',
  ]
  return parts.filter(Boolean).join(' · ')
}

async function load() {
  error.value = ''
  try {
    const response = await fetch('/mcp.json')
    if (!response.ok) throw new Error()
    catalog.value = await response.json()
  } catch {
    error.value = 'Could not load the tool catalog.'
  }
}
onMounted(load)
</script>

<template>
  <header>
    <nav>
      <a href="/" class="brand" aria-label="Extworks home"
        ><img src="../landing/images/logo.svg" width="30" height="30" alt="" /><span>Extworks</span></a
      >
      <a href="/api-docs">API docs</a>
      <a href="/mcp.json" class="download" download><Download :size="16" />Download JSON</a>
    </nav>
  </header>
  <main>
    <h1>MCP docs</h1>
    <p v-if="error" role="alert">{{ error }} <button @click="load">Retry</button></p>
    <p v-else-if="!catalog" role="status">Loading tools…</p>
    <template v-else>
      <p class="meta">
        {{ catalog.serverInfo.name }} v{{ catalog.serverInfo.version }} · MCP
        {{ catalog.protocolVersion }} · Streamable HTTP
      </p>
      <details class="connect">
        <summary>
          <Cable :size="19" />Connect a client
          <span v-if="mode === 'example'">Example</span>
          <span v-else>{{
            mode === 'off' ? 'Disabled' : mode === 'oauth' ? 'OAuth' : 'Bearer token'
          }}</span><ChevronDown />
        </summary>
        <div class="body">
          <p v-if="mode === 'off'">
            MCP is disabled on this installation. Configure <code>MCP_AUTH</code> and
            <code>MCP_URL</code> on the server to enable agent access. The catalog below shows the tools
            available in this build.
          </p>
          <template v-else>
            <p v-if="mode === 'example'">
              This example uses a bearer token. Ask the owner for a grant and replace the example URL
              with your server's MCP URL. Sign in as the owner to see this server's setup.
            </p>
            <p v-else>
              Create a grant in <a href="/admin/#/agents">Agent access</a>. Select only the projects and
              permissions your client needs. The dashboard session cannot authenticate MCP calls.
            </p>
            <p>
              Server URL <code>{{ endpoint }}</code>
            </p>
            <p v-if="usesToken">
              Store the one-time token in <code>EXTWORKS_MCP_TOKEN</code> in the client's environment.
              Restart the client after setting it.
            </p>
            <p v-else>
              Use the subject and client ID associated with the grant. Sign in through the configured
              OAuth provider when prompted by your client.
            </p>
            <h3>Codex</h3>
            <pre><code>codex mcp add extworks --url {{ endpoint }}{{ usesToken ? ' --bearer-token-env-var EXTWORKS_MCP_TOKEN' : '' }}</code></pre>
            <h3>Claude Code</h3>
            <template v-if="usesToken">
              <p>
                Merge this entry into your project's <code>.mcp.json</code>. Keep the environment
                variable reference in the file.
              </p>
              <pre><code>{{ claudeConfig }}</code></pre>
            </template>
            <pre v-else><code>claude mcp add --transport http extworks {{ endpoint }}</code></pre>
          </template>
          <p>{{ catalog.instructions }}</p>
        </div>
      </details>

      <div class="toolbar">
        <h2>
          Tools <span>{{ visible.length }}</span>
        </h2>
        <label
          ><Search :size="16" /><input
            v-model="query"
            type="search"
            aria-label="Search tools"
            placeholder="Search tools or scopes"
        /></label>
      </div>
      <p class="intro">
        This reference covers all tools. Each agent can discover only the tools allowed by its grant.
      </p>
      <p v-if="!visible.length" role="status">
        No tools match your search. <button @click="query = ''">Clear search</button>
      </p>
      <details v-for="tool in visible" :key="tool.name" class="tool">
        <summary>
          <code>{{ tool.name }}</code>
          <span :class="tool.annotations.readOnlyHint ? 'read' : 'write'">{{
            tool.annotations.readOnlyHint ? 'Read only' : 'Write'
          }}</span>
          <ChevronDown />
          <small>{{ tool.description }}</small>
        </summary>
        <div class="body">
          <h3>Required scopes</h3>
          <div v-if="tool.scopes" class="scopes">
            <code v-for="scope in tool.scopes" :key="scope">{{ scope }}</code>
          </div>
          <template v-else>
            <p>Permissions depend on the proposed operation.</p>
            <div v-for="(scopes, op) in tool.scopesByOperation" :key="op" class="scopes">
              <b>{{ op }}</b><code v-for="scope in scopes" :key="scope">{{ scope }}</code>
            </div>
          </template>
          <p v-for="(scope, flag) in tool.extraScopes" :key="flag">
            Setting <code>{{ flag }}</code> to true also requires <code>{{ scope }}</code>.
          </p>
          <p v-if="tool.name === 'create_project' || tool.scopesByOperation">
            Creating a project requires access to all current and future projects.
          </p>
          <p v-if="tool.name === 'preview_project'">
            If the result is <code>awaiting_approval</code>, ask the owner to review it in Agent access.
            Use <code>get_change</code> to check its state.
          </p>
          <p v-if="tool.annotations.idempotentHint">
            Use the change ID from <code>preview_project</code> once the proposal is ready. Check the
            receipt before assuming success.
          </p>
          <p v-if="tool.annotations.destructiveHint" class="warning">
            This operation can disrupt existing integrations. Review the proposed changes before applying
            them.
          </p>
          <p v-if="tool.name === 'change_project_key'">
            Server key rotation completes in Agent access. Only the owner sees the new secret.
          </p>
          <template v-if="tool.name === 'get_report'">
            <h3>Account activity and MCP tool calls</h3>
            <p>
              With <code>kind: "activity"</code>, each UTC day counts distinct active accounts on the web
              and through MCP. <code>combined</code> counts each account once across both channels.
              <code>signed_in</code> and <code>anonymous</code> count tool calls, including repeated
              calls and failures. Replaying the same event ID does not increase the count.
            </p>
            <p>
              The report uses server activity markers and retains 90 UTC dates including today. Dates
              before the first observation are omitted. Later days without activity show zeroes. Use
              <code>section: "days"</code> for pagination. For browser installations, choose
              <code>kind: "retention"</code>.
            </p>
          </template>
          <p v-if="tool.name === 'query_data'">
            The <code>activity</code> dataset tracks browser installations. For daily active accounts and
            MCP tool calls, use <code>get_report</code> with <code>kind: "activity"</code>.
          </p>
          <h3>Arguments</h3>
          <dl>
            <div v-for="(field, name) in tool.inputSchema.properties" :key="name">
              <dt>
                <code>{{ name }}</code>
                <strong v-if="tool.inputSchema.required?.includes(name)">Required</strong>
              </dt>
              <dd>
                {{ constraint(field) }}<small v-if="field.description">{{ field.description }}</small>
              </dd>
            </div>
          </dl>
          <div class="examples">
            <section>
              <h3>Example call · tools/call params</h3>
              <pre><code>{{ json({name: tool.name, arguments: tool.example.arguments}) }}</code></pre>
            </section>
            <section>
              <h3>Example result · data excerpt</h3>
              <pre><code>{{ json(tool.example.data) }}</code></pre>
            </section>
          </div>
          <p>
            Examples use synthetic data. Successful calls return <code>schemaVersion</code>,
            <code>meta</code>, <code>data</code> and <code>warnings</code> in
            <code>structuredContent</code>.
          </p>
          <details class="schema">
            <summary>Input schema <ChevronDown /></summary>
            <pre><code>{{ json(tool.inputSchema) }}</code></pre>
          </details>
          <details class="schema">
            <summary>Output schema <ChevronDown /></summary>
            <pre><code>{{ json(tool.outputSchema) }}</code></pre>
          </details>
        </div>
      </details>
    </template>
  </main>
</template>
