import { test } from 'node:test'
import assert from 'node:assert/strict'
import { generate, summary, steps, group, events, select, daily, percent } from '../src/data.ts'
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
