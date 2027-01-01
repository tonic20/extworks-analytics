import { test } from 'node:test'
import assert from 'node:assert/strict'
import { retention } from '../src/retention.ts'
import { generate } from '../src/demo.ts'
import { type Flow } from '../src/data.ts'

function goal(installation: string, day: number, version = '1.0', extra: Partial<Flow> = {}): Flow {
  return {
    installation,
    day,
    version,
    time: day * 86400000,
    channel: 'Extension',
    browser: 'Chrome',
    status: 'Reached goal',
    id: 'example',
    events: [],
    stage: 3,
    input: 'Tab',
    choice: '',
    reason: '',
    ...extra,
  }
}
test('Distinct windows include their first day, exclude the previous day, and use history before the chart', () => {
  const list = [
    goal('a', 0),
    goal('a', 0),
    goal('a', -3),
    goal('b', -6),
    goal('c', -7),
    goal('d', -29),
    goal('e', -30),
    goal('web', 0, 'Web', { channel: 'Web' }),
    goal('error', 0, '1.0', { status: 'Error' }),
    goal('', 0),
  ]
  const report = retention(list, {}, 7)
  assert.deepEqual(report.counts, [1, 2, 4])
  assert.equal(report.trend[0].counts[2], 4)
  assert.deepEqual(report.frequency, [3, 1, 0, 0])
  assert.deepEqual(retention(list, {}, 90).counts, report.counts)
  assert.deepEqual(retention(list, { channel: 'Web' }, 7).counts, [0, 0, 0])
})
test('Exact-day cohort maturity, duplicate returns and weighted totals', () => {
  const list = [
    goal('a', -14),
    goal('a', -7),
    goal('a', -7),
    goal('b', -8),
    goal('b', 0),
    goal('c', -7),
    goal('c', 0),
    goal('d', -6),
    goal('e', 0),
  ]
  const r = retention(list.reverse(), {}, 30)
  assert.equal(r.overall.n, 5)
  assert.deepEqual(
    r.overall.cells.find((c) => c.offset === 7),
    { offset: 7, eligible: 3, returned: 2 },
  )
  assert.deepEqual(
    r.overall.cells.find((c) => c.offset === 14),
    { offset: 14, eligible: 1, returned: 0 },
  )
  assert.deepEqual(
    r.overall.cells.find((c) => c.offset === 30),
    { offset: 30, eligible: 0, returned: 0 },
  )
  for (const [i, c] of r.overall.cells.entries()) {
    for (const key of ['eligible', 'returned'] as const)
      assert.equal(
        c[key],
        r.rows.reduce((n, row) => n + row.cells[i][key], 0),
      )
  }
})
test('Cohorts keep the first goal across upgrades, sources and date filters', () => {
  const list = [
    goal('a', 0, '2.0', { input: 'File' }),
    goal('a', -30),
    goal('b', -105),
    goal('b', -2, '2.0'),
  ]
  const first = retention(list, { version: '1.0', input: 'Tab' }, 90)
  assert.equal(first.overall.n, 1)
  assert.equal(first.overall.cells.at(-1)?.returned, 1)
  assert.equal(retention(list, { version: '2.0' }, 90).overall.n, 0)
  assert.equal(retention(list, {}, 30).overall.n, 0)
  assert.deepEqual(retention(list, { version: '2.0' }, 90).counts, [1, 2, 2])
})
test('Project fixtures contain repeat installation activity, separated by browser and project', () => {
  const seen = new Map<string, string>()
  for (const project of [0, 1]) {
    const data = generate(project)
    for (const f of data) {
      if (f.channel === 'Web') {
        assert.equal(f.installation, undefined)
        continue
      }
      assert.ok(f.installation)
      const scope = project + f.browser
      assert.equal(seen.get(f.installation) ?? scope, scope)
      seen.set(f.installation, scope)
    }
    assert.ok(retention(data, {}, 90).overall.cells.every((c) => c.returned > 0))
  }
})
