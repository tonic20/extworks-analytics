<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowLeft, Plus, KeyRound, Settings2, Copy } from '@lucide/vue'
import ProjectIcon from './ProjectIcon.vue'
import LogoutForm from './LogoutForm.vue'
import {
  agentsEnabled,
  api,
  blank,
  isAdditional,
  reasonKeys,
  title,
  type Project,
  type Rule,
} from './projects'
const props = defineProps<{ projects: Project[] }>()
const emit = defineEmits<{ refresh: [] }>()
const route = useRoute(),
  router = useRouter()
const selected = computed(
  () => props.projects.find((p) => p.id === route.query.project) ?? props.projects[0],
)
const form = ref(blank())
const eventLabels = ref<Record<string, string>>({})
const reasonLabels = ref<Record<string, string>>({})
const categories = ref<Record<string, string>>({})
const origins = ref(''),
  steps = ref(''),
  extra = ref(''),
  rules = ref('')
const busy = ref(false),
  message = ref(''),
  error = ref(''),
  secret = ref('')
function edit(p: Project) {
  form.value = structuredClone(p)
  eventLabels.value = { ...p.eventLabels }
  const entries = Object.entries(p.errorReasons ?? {})
  reasonLabels.value = Object.fromEntries(entries.map(([key, r]) => [key, r.label ?? '']))
  categories.value = Object.fromEntries(entries.map(([key, r]) => [key, r.category ?? '']))
  origins.value = (p.origins || []).join('\n')
  steps.value = p.steps.join('\n')
  extra.value = Object.keys(p.events)
    .filter((k) => isAdditional(p, k))
    .join('\n')
  const advanced = Object.entries(p.events).filter(([, v]) => Object.keys(v).length)
  rules.value = advanced.length ? JSON.stringify(Object.fromEntries(advanced), null, 2) : ''
  secret.value = message.value = error.value = ''
}
watch(
  selected,
  (p) => {
    if (p && p.id === form.value.id && p.revision === form.value.revision) return
    edit(p ?? blank())
  },
  { immediate: true },
)
const split = (s: string) => s.split(/[\s,]+/).filter(Boolean)
const stepsList = computed(() => split(steps.value))
const names = computed(() => [
  ...new Set(
    [...split(extra.value), ...stepsList.value, form.value.error, form.value.stop].filter(Boolean),
  ),
])
const reasonOptions = computed(() => {
  if (!form.value.error) return []
  try {
    const rule: Rule | undefined = JSON.parse(rules.value || '{}')[form.value.error]
    return reasonKeys(rule)
  } catch {
    return []
  }
})
const categoryOptions = computed(() => [
  ...new Set(reasonOptions.value.map((k) => categories.value[k]).filter(Boolean)),
])
const manualFeatures = computed({
  get: () => form.value.featureEvents !== undefined,
  set(manual: boolean) {
    const { error, stop } = form.value
    form.value.featureEvents = manual
      ? names.value.filter((key) => isAdditional({ steps: stepsList.value, error, stop }, key))
      : undefined
  },
})
function addFunnel() {
  const funnels = (form.value.funnels ??= [])
  funnels.push({ id: '', name: '', steps: ['', ''] })
}
async function save() {
  error.value = message.value = secret.value = ''
  busy.value = true
  try {
    const p = form.value
    const parsed: Record<string, Rule> = JSON.parse(rules.value || '{}')
    if (
      !parsed ||
      Array.isArray(parsed) ||
      typeof parsed !== 'object' ||
      Object.keys(parsed).some((k) => !names.value.includes(k))
    )
      throw Error('Rules must refer to events in this project.')
    const events = Object.fromEntries(
      names.value.map((k) => [k, Object.hasOwn(parsed, k) ? parsed[k] : {}]),
    )
    const data = {
      ...p,
      eventLabels: Object.fromEntries(
        names.value.filter((k) => eventLabels.value[k]).map((k) => [k, eventLabels.value[k]]),
      ),
      errorReasons: Object.fromEntries(
        reasonOptions.value.flatMap((k) => {
          const label = reasonLabels.value[k]
          const category = categories.value[k]
          return label || category ? [[k, { label, category }]] : []
        }),
      ),
      webRetention: p.channels.includes('web') && p.webRetention,
      origins: split(origins.value),
      steps: stepsList.value,
      featureEvents: p.featureEvents?.filter((key) => Object.hasOwn(events, key)) ?? null,
      events,
    }
    if (p.revision) await api('/' + encodeURIComponent(p.id), data, 'projects', 'PATCH')
    else await api('', data)
    await router.replace({ path: '/projects', query: { project: p.id } })
    emit('refresh')
    message.value = 'Saved'
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
async function key(op: string) {
  const p = form.value
  if (!window.confirm('Apply this key change now? Any replaced key will stop working immediately.'))
    return
  busy.value = true
  error.value = message.value = secret.value = ''
  try {
    const result = await api('/' + p.id + '/keys/' + op, { revision: p.revision })
    secret.value = result.secret
    p.revision = result.revision
    if (op.endsWith('server')) p.hasSecret = op.startsWith('rotate')
    else if (op.endsWith('report')) p.hasReportKey = op.startsWith('rotate')
    else p.publicKey = result.publicKey
    message.value = 'Key updated'
    emit('refresh')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
async function copy(value: string) {
  try {
    await navigator.clipboard.writeText(value)
    message.value = 'Copied'
  } catch {
    error.value = 'Select and copy the value manually.'
  }
}
const snippet = computed(() => {
  const { publicKey, events, channels, origins, webRetention } = form.value
  const web = channels.includes('web') ? { origins, webRetention } : {}
  const client = Object.fromEntries(Object.entries(events).filter(([, rule]) => !rule.serverOnly))
  return JSON.stringify({ key: publicKey, ...web, events: client }, null, 2)
})
function selectProject(p: Project) {
  router.replace({ path: '/projects', query: { project: p.id } })
  edit(p)
}
function dashboard() {
  router.push({ path: '/overview', query: { project: form.value.id } })
}
</script>
<template>
  <div class="shell settings">
    <div class="wrap-settings">
      <div class="between wrap">
        <button v-if="projects.length" class="link" @click="dashboard">
          <ArrowLeft :size="16" />Dashboard</button
        ><span v-else>Extworks Analytics</span>
        <div class="row">
          <a class="link" href="/api-docs" target="_blank" rel="noopener">API docs</a>
          <button v-if="agentsEnabled" class="link" @click="router.push('/agents')">Agent access</button
          ><LogoutForm />
        </div>
      </div>
      <div class="between wrap">
        <h1>Projects</h1>
        <button class="btn primary" @click="edit(blank())" :disabled="busy">
          <Plus :size="16" />New project
        </button>
      </div>
      <div class="settings-grid">
        <div class="project-list">
          <button
            v-for="p in projects"
            :key="p.id"
            :class="{ active: p.id === form.id && form.revision }"
            :disabled="busy"
            @click="selectProject(p)"
          >
            <ProjectIcon :project="p" /><b>{{ p.name }}</b
            ><small>{{ p.enabled ? 'Collecting enabled' : 'Paused' }} · {{ p.id }}</small>
          </button>
          <p v-if="!projects.length">Create your first project to start collecting events.</p>
        </div>
        <div class="settings-panel">
          <form class="card fields" @submit.prevent="save">
            <h2 class="row">
              <Settings2 :size="18" />{{ form.revision ? 'Project settings' : 'New project' }}
            </h2>
            <label
              >Project name<input
                v-model.trim="form.name"
                required
                maxlength="120"
                placeholder="My site"
            /></label>
            <label
              >Project ID<input
                v-model.trim="form.id"
                :readonly="!!form.revision"
                required
                pattern="[a-z][a-z0-9\-]{0,62}"
                placeholder="my-site"
            /></label>
            <label
              >Project website<input
                type="url"
                v-model.trim="form.website"
                placeholder="https://example.org"
                maxlength="300"
              />
              <small
                >Optional. The icon comes from this site or the first HTTPS origin below. Website
                settings affect only the icon.</small
              >
            </label>
            <label class="row"
              ><input type="checkbox" v-model="form.enabled" />Enable event collection</label
            >
            <div class="row wrap">
              <label class="row" v-for="ch in ['web', 'extension', 'event']" :key="ch"
                ><input type="checkbox" v-model="form.channels" :value="ch" />{{
                  ch === 'event' ? 'Event only' : ch === 'web' ? 'Website' : 'Extension'
                }}</label
              >
            </div>
            <label v-if="form.channels.includes('web')" class="row"
              ><input type="checkbox" v-model="form.webRetention" />Accept persistent browser IDs for
              retention</label
            >
            <label
              >Allowed origins<textarea
                v-model="origins"
                rows="2"
                placeholder="https://example.org"
              ></textarea
              ><small
                >One exact origin per line, including the scheme and no path. For Firefox extensions,
                enable the extension channel and add moz-extension://*.</small
              ></label
            >
            <label
              v-if="
                form.allTime ||
                (form.channels.length === 1 && form.channels.includes('web') && !form.webRetention)
              "
            >
              <span class="row"><input type="checkbox" v-model="form.allTime" />All-time funnel</span>
              <small
                >Count every start and allow completion at any time. Keep these flow events indefinitely,
                even during scheduled cleanup. Requires the website channel alone with browser retention
                off.</small
              >
            </label>
            <label
              >Funnel steps<textarea
                v-model="steps"
                required
                rows="3"
                placeholder="started&#10;completed"
              ></textarea
              ><small
                >One event per line in order. The first starts an attempt and the last marks
                success.</small
              ></label
            >
            <div class="paired">
              <label>Error event<input v-model.trim="form.error" placeholder="Optional" /></label
              ><label>Stop event<input v-model.trim="form.stop" placeholder="Optional" /></label>
            </div>
            <label
              >Additional events<textarea
                rows="2"
                v-model="extra"
                placeholder="Optional feature events"
              ></textarea>
            </label>
            <fieldset class="features">
              <legend>Feature usage</legend>
              <label class="row">
                <input type="checkbox" v-model="manualFeatures" />Choose events manually
              </label>
              <small v-if="!manualFeatures">Overview shows all additional events by default.</small>
              <template v-else>
                <small
                  >Overview shows selected events with activity in the current report. Clear all to hide
                  this section. Your choices only affect Overview.</small
                >
                <div v-if="names.length" class="feature-options">
                  <label v-for="name in names" :key="name" class="row">
                    <input type="checkbox" v-model="form.featureEvents" :value="name" />
                    {{ name }}
                  </label>
                </div>
                <small v-else>Enter event names above to choose from them.</small>
                <button
                  v-if="form.featureEvents?.length"
                  type="button"
                  class="link"
                  @click="form.featureEvents = []"
                >
                  Clear all
                </button>
              </template>
            </fieldset>
            <fieldset v-if="!form.allTime" class="features">
              <legend>Additional funnels</legend>
              <small
                >Reuse registered events in any number of steps across funnels. Every funnel appears in
                the project report.</small
              >
              <details
                v-for="(f, i) in form.funnels"
                :key="i"
                :open="!form.revision || i >= (selected?.funnels?.length ?? 0)"
              >
                <summary>{{ f.name || 'New funnel' }}</summary>
                <div class="paired">
                  <label>Funnel name<input required maxlength="80" v-model.trim="f.name" /></label>
                  <label
                    >Funnel ID<input required pattern="[a-z][a-z0-9\-]{0,62}" v-model.trim="f.id"
                  /></label>
                </div>
                <div class="row" v-for="(_, j) in f.steps" :key="j">
                  <select required :aria-label="'Step ' + (j + 1)" v-model="f.steps[j]">
                    <option disabled value="">Choose event</option>
                    <option v-for="event in names" :key="event" :value="event">{{ event }}</option>
                  </select>
                  <button
                    type="button"
                    class="link"
                    v-if="f.steps.length > 2"
                    @click="f.steps.splice(j, 1)"
                  >
                    Remove step
                  </button>
                </div>
                <button type="button" class="link" v-if="f.steps.length < 16" @click="f.steps.push('')">
                  Add step
                </button>
                <div class="paired">
                  <label
                    >Error event<select v-model="f.error">
                      <option value="">None</option>
                      <option v-for="event in names" :key="event">{{ event }}</option>
                    </select></label
                  >
                  <label
                    >Stop event<select v-model="f.stop">
                      <option value="">None</option>
                      <option v-for="event in names" :key="event">{{ event }}</option>
                    </select></label
                  >
                </div>
                <label class="row"><input type="checkbox" v-model="f.allTime" />No deadline</label>
                <small v-if="f.allTime"
                  >Requires server-only web events. These steps and features are retained indefinitely.
                  Removing them allows scheduled cleanup.</small
                >
                <button type="button" class="link" @click="form.funnels?.splice(i, 1)">
                  Remove funnel
                </button>
              </details>
              <button
                type="button"
                class="link"
                v-if="(form.funnels?.length ?? 0) < 16"
                @click="addFunnel"
              >
                Add funnel
              </button>
            </fieldset>
            <details>
              <summary>Event properties and breakdown</summary>
              <small
                >Set serverOnly to true on a rule to require the server key and exclude browser
                IDs.</small
              >
              <label
                >Allowed property values (JSON)<textarea
                  v-model.trim="rules"
                  rows="6"
                  placeholder='{"started":{"key":"input","values":["file","tab"]}}'
                ></textarea>
              </label>
              <label
                >Breakdown event<input
                  v-model.trim="form.dimension"
                  placeholder="Optional event with a property"
              /></label>
            </details>
            <details v-if="names.length">
              <summary>Event display names</summary>
              <small>Optional names for reports. Event keys and SDK settings stay the same.</small>
              <div v-for="name in names" :key="name" class="display-row">
                <span>{{ name }}</span>
                <input
                  :aria-label="'Event name for ' + name"
                  v-model.trim="eventLabels[name]"
                  maxlength="80"
                  :placeholder="title(name)"
                />
              </div>
            </details>
            <details v-if="form.error">
              <summary>Error names and categories</summary>
              <small
                >Reasons come from the error event's allowed values. Group reasons by typing the same
                category name. Leave all categories blank to hide the breakdown.</small
              >
              <datalist id="project-categories">
                <option v-for="category in categoryOptions" :key="category" :value="category" />
              </datalist>
              <div v-for="reason in reasonOptions" :key="reason" class="display-row reason">
                <span>{{ reason }}</span>
                <label
                  >Display name<input
                    :aria-label="'Error name for ' + reason"
                    v-model.trim="reasonLabels[reason]"
                    maxlength="80"
                    :placeholder="title(reason)"
                /></label>
                <label
                  >Category<input
                    :aria-label="'Category for ' + reason"
                    v-model.trim="categories[reason]"
                    maxlength="80"
                    list="project-categories"
                    placeholder="Optional"
                /></label>
              </div>
              <small v-if="!reasonOptions.length">Check the event properties above.</small>
            </details>
            <div class="between">
              <button class="btn primary" :disabled="busy">
                {{ form.revision ? 'Save settings' : 'Create project' }}
              </button>
              <button v-if="form.revision" type="button" class="link" @click="dashboard">
                View reports
              </button>
            </div>
          </form>
          <p role="alert" v-if="error" class="feedback problem">{{ error }}</p>
          <p role="status" v-if="message" class="feedback">{{ message }}</p>
          <section class="card fields" v-if="form.revision">
            <h2 class="row"><KeyRound :size="18" />Project keys</h2>
            <h3>Public write key</h3>
            <small
              >Set <code>key</code> in the browser SDK. It sends this public key as a Bearer token to
              /v1/events.</small
            >
            <code v-if="form.publicKey">{{ form.publicKey }}</code>
            <div class="row wrap">
              <button class="link" v-if="form.publicKey" @click="copy(form.publicKey)">
                <Copy :size="14" />Copy key
              </button>
              <button class="link" @click="key('rotate-public')" :disabled="busy">
                {{ form.publicKey ? 'Rotate public key' : 'Issue public key' }}
              </button>
              <button
                v-if="form.publicKey"
                class="danger"
                @click="key('revoke-public')"
                :disabled="busy"
              >
                Revoke public key
              </button>
            </div>
            <details v-if="form.publicKey">
              <summary>SDK configuration</summary>
              <pre>{{ snippet }}</pre>
              <button class="link" @click="copy(snippet)">Copy configuration</button>
            </details>
            <h3>Server key</h3>
            <small
              >Send this key as a Bearer token to /v1/events from your backend. Omit the Origin header
              and keep the key out of browser code.</small
            >
            <div class="row wrap">
              <button class="link" @click="key('rotate-server')" :disabled="busy">
                {{ form.hasSecret ? 'Rotate server key' : 'Issue server key' }}
              </button>
              <button
                v-if="form.hasSecret"
                class="danger"
                @click="key('revoke-server')"
                :disabled="busy"
              >
                Revoke server key
              </button>
            </div>
            <h3>Report key</h3>
            <small>
              Read aggregate reports for this project from your backend. This key excludes individual
              journeys and project settings. Keep it out of browser code.
            </small>
            <div class="row wrap">
              <button class="link" @click="key('rotate-report')" :disabled="busy">
                {{ form.hasReportKey ? 'Rotate report key' : 'Issue report key' }}
              </button>
              <button
                v-if="form.hasReportKey"
                class="danger"
                @click="key('revoke-report')"
                :disabled="busy"
              >
                Revoke report key
              </button>
            </div>
            <div v-if="secret" class="reveal">
              <strong>Copy now. This key is shown once.</strong><code>{{ secret }}</code>
              <button class="link" @click="copy(secret)">
                {{ secret.startsWith('rk_') ? 'Copy report key' : 'Copy server key' }}
              </button>
            </div>
          </section>
        </div>
      </div>
    </div>
  </div>
</template>
<style scoped>
.paired {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
}
.wrap-settings {
  width: min(980px, 94%);
  margin: auto;
  padding: 28px 0 64px;
  display: grid;
  gap: 26px;
}
.settings-grid {
  display: grid;
  grid-template-columns: 230px minmax(0, 1fr);
  gap: 24px;
  align-items: start;
}
.project-list,
.settings-panel,
.fields {
  display: grid;
  gap: 16px;
  min-width: 0;
}
.fields {
  padding: 24px;
}
.project-list {
  gap: 4px;
}
.project-list button .project-icon {
  grid-row: span 2;
}
.project-list button {
  display: grid;
  grid-template-columns: 22px minmax(0, 1fr);
  gap: 4px 10px;
  padding: 14px;
  border-radius: 10px;
  overflow-wrap: anywhere;
  min-width: 0;
}
.project-list button:hover,
.project-list .active {
  background: var(--tint);
  color: var(--brand);
}
label:not(.row) {
  display: grid;
  gap: 7px;
  font-weight: 600;
  min-width: 0;
}
label.row {
  gap: 7px;
}
.features {
  display: grid;
  min-width: 0;
  margin: 0;
  padding: 14px;
  gap: 10px;
  border: 1px solid var(--line);
  border-radius: 8px;
}
.features legend {
  font-weight: 600;
}
.feature-options {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 220px), 1fr));
  gap: 8px;
  max-height: 320px;
  overflow: auto;
  padding: 5px;
  overflow-wrap: anywhere;
}
.features input {
  flex-shrink: 0;
}
.features button {
  justify-self: start;
}
small {
  font-size: 13px;
  font-weight: 400;
  color: var(--muted);
  line-height: 1.55;
}
input:not([type='checkbox']),
textarea,
code,
pre {
  min-width: 0;
  width: 100%;
  padding: 11px;
  border: 1px solid var(--line);
  border-radius: 8px;
  font: inherit;
  background: var(--paper);
  font-weight: 400;
  line-height: 1.4;
}
input:read-only:not([type='checkbox']),
code,
pre {
  background: var(--bg);
}
code,
pre {
  display: block;
  font: 13px/1.6 monospace;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
textarea {
  resize: vertical;
}
input[type='checkbox'] {
  accent-color: var(--brand);
  width: 16px;
  height: 16px;
}
summary {
  cursor: pointer;
  color: var(--brand);
  font-weight: 600;
}
details[open] summary {
  margin-bottom: 16px;
}
details label + label {
  margin-top: 12px;
}
.display-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.3fr);
  gap: 10px;
  margin-top: 12px;
  align-items: center;
}
.display-row.reason {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}
.display-row span {
  font: 13px monospace;
  overflow-wrap: anywhere;
}
.display-row label {
  margin: 0;
  font-size: 13px;
}
.danger,
.problem {
  color: var(--coral);
}
.reveal {
  display: grid;
  gap: 12px;
  background: var(--tint);
  padding: 16px;
  border-radius: 10px;
}
.feedback {
  position: sticky;
  bottom: 15px;
  padding: 12px 16px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: var(--paper);
  box-shadow: 0 6px 24px #15162c15;
}
@media (max-width: 700px) {
  .settings-grid,
  .display-row,
  .display-row.reason,
  .paired {
    grid-template-columns: 1fr;
  }
  .wrap-settings {
    padding-top: 18px;
  }
  .fields {
    padding: 16px;
  }
}
</style>
