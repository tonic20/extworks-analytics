import { chromium, firefox, webkit } from 'playwright'
import assert from 'node:assert/strict'

const [, , site, endpoint] = process.argv
for (const [engine, name] of [
  [chromium, 'chrome'],
  [firefox, 'firefox'],
  [webkit, 'safari'],
]) {
  const browser = await engine.launch()
  try {
    const page = await browser.newPage()
    const errors = []
    page.on('pageerror', (err) => errors.push(err.message))
    await page.goto(site)
    const result = await page.evaluate(
      async ({ endpoint, name }) => {
        const { createAnalytics, createWebAnalytics, webStorage } = await import('/sdk/index.js')
        let granted = false
        let privateWindow = false
        let time = Date.now()
        const attempts = []
        const options = {
          local: webStorage(),
          events: { task_opened: {}, task_edited: {}, task_saved: {}, reminder_enabled: {} },
          browser: name,
          version: '1.0',
          endpoint,
          consent: () => granted,
          privateWindow: () => privateWindow,
          clock: () => time,
          async transport(url, init) {
            const res = await fetch(url, init)
            if (!res.ok) throw Error(String(res.status))
            attempts.push(await res.clone().json())
            if (attempts.length === 1) throw Error('Simulate lost response')
            return res
          },
        }
        const client = createAnalytics('pk_sample-board', 'extension', options)
        await client.begin().track('task_opened')
        granted = true
        privateWindow = true
        await client.begin().track('task_opened')
        if (localStorage.length || attempts.length) throw Error('Consent or private-window leak')
        privateWindow = false
        const run = client.begin()
        await run.track('task_opened')
        time += 6000
        await client.flush()
        await run.track('task_edited')
        await run.track('task_saved')
        await client.withdraw()
        await run.track('reminder_enabled')
        if (localStorage.length) throw Error('Withdrawal did not purge the queue and ID')
        const web = {
          origins: [location.origin],
          endpoint,
          transport: options.transport,
          events: ['checkout_started', 'order_reviewed', 'order_placed'],
          key: 'pk_sample-store',
          webRetention: true,
        }
        const old = 'analytics.installation.sample-store'
        const existing = crypto.randomUUID()
        localStorage.setItem(old, existing)
        const store = createWebAnalytics(web)
        const first = store.begin()
        await first.track('checkout_started')
        if (localStorage.getItem('extworks.installation') !== existing || localStorage.getItem(old)) {
          throw Error('A returning visitor lost their installation')
        }
        await first.track('order_reviewed')
        await first.track('order_placed')
        store.dispose()
        const returning = createWebAnalytics(web)
        await returning.begin().track('checkout_started')
        returning.dispose()
        const anonymous = createWebAnalytics({
          key: 'pk_sample-board',
          events: options.events,
          origins: web.origins,
          endpoint,
          transport: web.transport,
        })
        await anonymous.begin().track('task_opened')
        anonymous.dispose()
        return attempts
      },
      { endpoint, name },
    )
    assert.deepEqual(errors, [])
    assert.equal(result.length, 9)
    assert.equal(result[1].duplicates, 1)
    assert.equal(
      result.reduce((sum, r) => sum + r.inserted, 0),
      8,
    )
    console.log(
      engine.name(),
      'opt-in, CORS, retry, withdrawal and web identity and an anonymous flow passed',
    )
  } finally {
    await browser.close()
  }
}
