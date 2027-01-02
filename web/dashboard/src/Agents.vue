<script setup lang="ts">
import { onMounted, ref, computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowLeft, KeyRound, RefreshCw, ShieldCheck } from '@lucide/vue'
import { api, type Project } from './projects'
import LogoutForm from './LogoutForm.vue'

type Grant = {
  id: string
  name: string
  projects: string[]
  allProjects: boolean
  scopes: string[]
  expiresAt: string
  lastUsed: string | null
  revokedAt: string | null
  subject?: string
  clientId?: string
}
type Change = {
  changeId: string
  grantId: string
  state: string
  expiresAt: string
  plan: {
    projectId: string
    operation: string
    action?: string
    expectedRevision: number
    reasons: string[]
    diff: Record<string, { before: unknown; after: unknown }>
  }
}
type Overview = {
  issuer: string
  resource: string
  grants: Grant[]
  scopes: string[]
  pending: Change[]
  usage: { tool: string; calls: number; failures: number; p95Ms: number }[]
}
const props = defineProps<{ projects: Project[] }>()
const emit = defineEmits<{ refresh: [] }>()
const router = useRouter()
const route = useRoute()
const data = ref<Overview>()
const busy = ref(false)
const error = ref('')
const secret = ref('')
const message = ref('')
const defaults = () => ({
  name: '',
  days: 30,
  projects: props.projects.slice(0, 1).map((p) => p.id),
  allProjects: false,
  scopes: ['projects:read', 'reports:read'],
  subject: '',
  clientId: '',
})
const form = ref(defaults())
const scopeError = computed(() => {
  const scopes = form.value.scopes
  if (scopes.includes('identifiers:read') && !scopes.includes('data:read'))
    return 'Select Query stored rows to access installation IDs.'
  if (
    !scopes.includes('projects:read') &&
    scopes.some((s) => ['projects:write', 'keys:write', 'sdk:read'].includes(s))
  )
    return 'Select View project settings to manage projects or use keys.'
  return ''
})
const pending = computed(
  () =>
    data.value?.pending.filter((p) => !route.query.change || p.changeId === route.query.change) ?? [],
)
const descriptions: Record<string, string> = {
  'projects:read': 'View project settings',
  'reports:read': 'Read aggregate reports',
  'journeys:read': 'Inspect individual attempts',
  'data:read': 'Query stored rows',
  'identifiers:read': 'Expose installation IDs with data access',
  'sdk:read': 'Read public SDK keys with project access',
  'projects:create': 'Create projects across this installation',
  'projects:write': 'Change settings with project access',
  'keys:write': 'Request key changes with project access',
}
const date = (v: string | null) => (v ? new Date(v).toLocaleString() : 'Never')
async function load(path = '', body?: unknown) {
  if (busy.value) return
  busy.value = true
  message.value = error.value = ''
  try {
    if (body) {
      const result = await api(path, body, 'agents')
      secret.value = result.token || result.secret || ''
      if (!path) form.value = defaults()
      message.value = result.revoked
        ? 'Access revoked.'
        : result.grant
          ? 'Access granted.'
          : result.change.state === 'ready'
            ? 'Approved. The agent can now apply this change.'
            : result.change.state === 'committed'
              ? 'Key rotated.'
              : 'Change rejected.'
      if (result.change?.state === 'committed') emit('refresh')
      if (route.query.change) await router.replace('/agents')
      window.scrollTo(0, 0)
    }
    data.value = await api('', undefined, 'agents')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
function issue() {
  const f = form.value
  void load('', { ...f, projects: f.allProjects ? [] : f.projects })
}
onMounted(() => load())
</script>

<template>
  <div class="shell">
    <main class="agents">
      <nav class="between wrap">
        <button class="link" @click="router.push('/projects')"><ArrowLeft :size="16" />Projects</button>
        <div class="row">
          <a class="link" href="/admin/docs" target="_blank" rel="noopener">API docs</a>
          <LogoutForm />
        </div>
      </nav>
      <div class="between">
        <h1>Agent access</h1>
        <button class="link" :disabled="busy" @click="load()"><RefreshCw :size="15" />Refresh</button>
      </div>
      <div v-if="error" role="alert">{{ error }}</div>
      <div v-if="message || secret" class="notice" role="status">
        {{ message }}
        <template v-if="secret"
          ><strong>Copy this credential now. It will only be shown once.</strong><code>{{ secret }}</code
          ><button class="link" @click="secret = message = ''">Dismiss</button></template
        >
      </div>
      <template v-if="data">
        <p class="muted">
          {{ data.resource }} · {{ data.issuer ? 'OAuth · ' + data.issuer : 'Bearer tokens' }}
        </p>
        <section v-if="pending.length || route.query.change" class="stack">
          <h2 class="row"><ShieldCheck :size="18" />Project changes</h2>
          <p v-if="!pending.length">This proposal has expired or is no longer pending.</p>
          <button v-if="route.query.change" class="link" @click="router.replace('/agents')">
            Show all proposals
          </button>
          <article v-for="change in pending" :key="change.changeId" class="card stack">
            <h3>{{ change.plan.action || change.plan.operation }} · {{ change.plan.projectId }}</h3>
            <p>
              Requested by {{ data.grants.find((g) => g.id === change.grantId)?.name }} · Revision
              {{ change.plan.expectedRevision }} · Expires {{ date(change.expiresAt) }}
            </p>
            <strong v-for="reason in change.plan.reasons" :key="reason">{{ reason }}</strong>
            <div v-for="(diff, key) in change.plan.diff" :key="key">
              <b>{{ key }}</b>
              <div class="columns">
                <div>
                  Before
                  <pre>{{ JSON.stringify(diff.before, null, 2) }}</pre>
                </div>
                <div>
                  After
                  <pre>{{ JSON.stringify(diff.after, null, 2) }}</pre>
                </div>
              </div>
            </div>
            <div class="row">
              <button
                v-if="change.state === 'awaiting_approval'"
                :disabled="busy || !!secret"
                class="btn primary"
                @click="load('/' + change.changeId + '/approve', {})"
              >
                {{
                  change.plan.action === 'rotate-server' ? 'Rotate server key now' : 'Approve'
                }}</button><span v-else>Ready to apply</span>
              <button
                class="link danger"
                :disabled="busy || !!secret"
                @click="load('/' + change.changeId + '/reject', {})"
              >
                Reject
              </button>
            </div>
          </article>
        </section>
        <div class="columns">
          <form class="card stack" @submit.prevent="issue">
            <h2 class="row"><KeyRound :size="18" />New grant</h2>
            <label
              >Agent name<input
                v-model.trim="form.name"
                required
                maxlength="120"
                placeholder="Reporting assistant"
            /></label>
            <template v-if="data.issuer"
              ><label>OAuth subject<input v-model.trim="form.subject" required /></label
              ><label>Client ID<input v-model.trim="form.clientId" required /></label
            ></template>
            <label
              >Valid for (days)<input
                v-model.number="form.days"
                type="number"
                min="1"
                max="365"
                required
            /></label>
            <fieldset>
              <legend>Projects</legend>
              <label class="row"
                ><input
                  type="checkbox"
                  v-model="form.allProjects"
                  @change="form.scopes = form.scopes.filter((s) => s !== 'projects:create')"
                />All current and future projects</label
              >
              <div v-if="!form.allProjects" class="options">
                <label v-for="p in projects" :key="p.id" class="row"
                  ><input type="checkbox" v-model="form.projects" :value="p.id" />{{ p.name }} ·
                  {{ p.id }}</label
                >
              </div>
            </fieldset>
            <fieldset>
              <legend>Permissions</legend>
              <label v-for="scope in data.scopes" :key="scope" class="row"
                ><input
                  type="checkbox"
                  v-model="form.scopes"
                  :value="scope"
                  :disabled="scope === 'projects:create' && !form.allProjects"
                />{{ descriptions[scope] }}</label
              >
            </fieldset>
            <p v-if="scopeError" class="danger">{{ scopeError }}</p>
            <button
              class="btn primary"
              :disabled="
                busy ||
                !!secret ||
                !!scopeError ||
                !form.scopes.length ||
                (!form.allProjects && !form.projects.length)
              "
            >
              Grant access
            </button>
          </form>
          <section class="stack">
            <article v-if="data.usage.length" class="card stack">
              <h2>Tool calls · Last 24 hours</h2>
              <div v-for="row in data.usage" :key="row.tool">
                <b>{{ row.tool }}</b>
                <p class="muted">
                  {{ row.calls }} calls · {{ row.failures }} failed · p95 {{ row.p95Ms }} ms
                </p>
              </div>
            </article>
            <h2>Issued grants</h2>
            <p v-if="!data.grants.length" class="muted">No agents have access yet.</p>
            <article class="card stack" v-for="g in data.grants" :key="g.id">
              <div class="between">
                <h3>{{ g.name }}</h3>
                <span v-if="g.revokedAt">Revoked</span
                ><button
                  v-else
                  class="link danger"
                  :disabled="busy || !!secret"
                  @click="load('/' + g.id + '/revoke', {})"
                >
                  Revoke
                </button>
              </div>
              <p v-if="g.subject">{{ g.subject }} · {{ g.clientId }}</p>
              <p>{{ g.allProjects ? 'All projects' : g.projects.join(', ') }}</p>
              <div class="chips">
                <code v-for="s in g.scopes" :key="s">{{ s }}</code>
              </div>
              <small class="muted"
                >Expires {{ date(g.expiresAt) }} · Last used {{ date(g.lastUsed) }}</small
              >
            </article>
          </section>
        </div>
      </template>
    </main>
  </div>
</template>
<style scoped>
.agents,
.stack,
.notice {
  display: grid;
  gap: 16px;
  min-width: 0;
  align-content: start;
}
.agents {
  max-width: 1050px;
  margin: auto;
  padding: 32px 20px;
  gap: 24px;
  overflow-wrap: anywhere;
  line-height: 1.45;
}
.columns {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 22px;
  align-items: start;
}
.card,
.notice {
  padding: 21px;
}
.notice,
code {
  background: var(--tint);
  border-radius: 8px;
}
.danger,
[role='alert'] {
  color: var(--coral);
}
input:not([type='checkbox']),
fieldset,
pre {
  border: 1px solid var(--line);
  border-radius: 8px;
  padding: 10px;
  width: 100%;
  margin: 5px 0 0;
  min-width: 0;
}
input[type='checkbox'] {
  width: 16px;
  height: 16px;
  accent-color: var(--brand);
  flex-shrink: 0;
}
fieldset .row {
  padding: 3px 0;
}
.options {
  max-height: 210px;
  overflow: auto;
}
legend,
label:not(.row) {
  font-weight: 600;
}
pre {
  white-space: pre-wrap;
  background: var(--bg);
}
.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
code {
  padding: 4px 7px;
  font-size: 13px;
}
@media (max-width: 720px) {
  .columns {
    grid-template-columns: 1fr;
  }
  .agents {
    padding: 18px 12px;
  }
  .card {
    padding: 14px;
  }
}
</style>
