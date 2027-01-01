import { test } from 'node:test'
import assert from 'node:assert/strict'
import { generate, steps } from '../src/demo.ts'
import { blank, eventLabel, reasonKeys, reasonLabel } from '../src/projects.ts'
import { summary, group, events, select, daily, percent, errorBreakdown } from '../src/data.ts'

test('project labels and categories are independent of property and event names', () => {
  const rows = [
    { name: 'full', e: 2 },
    { name: 'busy', e: 1 },
    { name: 'short', e: 0 },
    { name: 'unknown', e: 0 },
    { name: 'locked', e: 1 },
    { name: 'retired', e: 2 },
  ]
  const stats = { n: 12, pending: 2 }
  const p = {
    ...blank(),
    eventLabels: { save: 'Save draft' },
    errorReasons: {
      full: { label: 'No space', category: 'Storage' },
      busy: { category: 'Storage' },
      locked: { category: 'Permissions' },
      missing: { category: 'File selection' },
    },
  }
  assert.equal(eventLabel(p, 'save'), 'Save draft')
  assert.equal(eventLabel(blank(), 'save'), 'Save')
  assert.equal(reasonLabel(p, 'full'), 'No space')
  assert.equal(reasonLabel(blank(), 'full'), 'Full')
  assert.deepEqual(reasonKeys({}), ['other'])
  assert.deepEqual(reasonKeys({ values: ['full'], required: true }), ['full'])
  assert.deepEqual(reasonKeys({ values: ['full', 'other'] }), ['full', 'other'])
  const result = errorBreakdown(p.errorReasons, rows, stats)
  assert.deepEqual(
    result.map((g) => [g.label, g.count, g.rate]),
    [
      ['Storage', 3, '30.0%'],
      ['Permissions', 1, '10.0%'],
      ['File selection', 0, '0.0%'],
      ['Uncategorized', 2, '20.0%'],
    ],
  )
  assert.equal(result.flatMap((g) => g.rows).length, 4)
  assert.deepEqual(errorBreakdown({ full: { label: 'Storage full' } }, rows, stats), [])
  assert.equal(errorBreakdown(p.errorReasons, [], { n: 1, pending: 1 })[0].rate, '—')
  assert.equal(errorBreakdown(p.errorReasons, [], { n: 1, pending: 1 }, true)[0].rate, '0.0%')
})
for (const project of [0, 1]) {
  const data = generate(project)
  test('Ordered goals and distinct attempts for project ' + project, () => {
    assert.equal(new Set(data.map((f) => f.id)).size, data.length)
    for (const f of data) {
      assert.deepEqual(
        f.events.filter((k) => steps[project].includes(k)),
        steps[project].slice(0, f.stage),
      )
      assert.equal(f.stage === steps[project].length, f.status === 'Reached goal')
      assert.equal(!!f.reason, f.status !== 'Reached goal')
      if (f.events.some((e) => e.startsWith('file_'))) assert.equal(f.input, 'File')
    }
  })
  test('Totals, filters and terminal outcomes reconcile for project ' + project, () => {
    for (const n of [7, 30, 90]) {
      const rows = select(data, { browser: 'Chrome' }).filter((f) => f.day > -n)
      assert.ok(rows.every((f) => f.browser === 'Chrome'))
      const s = summary(rows)
      const days = daily(rows, 1 - n, n)
      for (const key of ['n', 'e', 'g'] as const)
        assert.equal(
          days.reduce((total, d) => total + d[key], 0),
          s[key],
        )
      assert.equal(
        group(
          rows.filter((f) => f.reason),
          'reason',
        ).reduce((total, f) => total + f.n, 0),
        s.n - s.g,
      )
    }
  })
  if (project)
    test('Repeated selections increase count and leave reach unchanged', () => {
      const r = events(data, 180).find((x) => x.key === 'theme_selected')!
      assert.equal(
        r.daily.reduce((sum, n) => sum + n, 0),
        r.count,
      )
      assert.ok(r.count > r.reach)
      assert.equal(r.reach, data.filter((f) => !!f.choice).length)
    })
}
test('Zero denominator is distinct from zero percent', () => {
  assert.equal(percent(0, 0), '—')
  assert.equal(percent(0, 4), '0.0%')
  assert.equal(summary([]).metrics[2], null)
})
