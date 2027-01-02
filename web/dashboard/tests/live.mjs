import { randomUUID } from 'node:crypto'
import { chromium } from 'playwright'
import assert from 'node:assert/strict'
const browser = await chromium.launch()
try {
  const page = await browser.newPage()
  const errors = []
  page.setDefaultTimeout(5000)
  page.on('pageerror', (err) => errors.push(err.message))
  const click = (name) => page.getByRole('button', { name, exact: true }).first().click()
  const text = (value) => page.getByText(value, { exact: false }).first().waitFor()
  const docsLink = page.getByRole('navigation').getByRole('link', { name: 'API docs' })
  const mcpLink = page.getByRole('navigation').getByRole('link', { name: 'MCP docs' })
  const privateRequests = []
  page.on('request', (r) => {
    if (r.url().includes('/v1/')) privateRequests.push(r.url())
  })
  for (const width of [375, 1440]) {
    await page.setViewportSize({ width, height: 900 })
    await page.goto(process.argv[2])
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), width)
    assert.ok(
      await page.evaluate(() => [...document.images].every((img) => !img.src || img.naturalWidth > 0)),
    )
    await page.getByLabel('Enlarge Retention').click()
    const viewer = page.getByRole('dialog')
    await viewer.waitFor()
    assert.match(
      await viewer.locator('img').getAttribute('src'),
      /\/assets\/build\/retention-[\w-]+\.png$/,
    )
    await click('Close')
    await viewer.waitFor({ state: 'hidden' })
  }
  const cached = await page.evaluate(() =>
    performance.getEntriesByType('resource').filter((r) => r.name.includes('/assets/build/')),
  )
  assert.ok(cached.length >= 5)
  assert.ok(cached.every((r) => r.transferSize === 0))
  assert.equal(await docsLink.getAttribute('href'), '/api-docs')
  assert.equal(await mcpLink.getAttribute('href'), '/mcp-docs')
  await docsLink.click()
  await page.getByText('/v1/events', { exact: true }).first().waitFor()
  await page.getByRole('link', { name: 'MCP docs' }).click()
  await page.getByText('Connect a client').click()
  assert.equal(page.url(), process.argv[2] + '/mcp-docs')
  await text('codex mcp add extworks --url https://analytics.example.org/mcp')
  assert.equal(
    await page.locator('#app').getAttribute('data-endpoint'),
    'https://analytics.example.org/mcp',
  )
  await docsLink.click()
  await page.getByText('/v1/events', { exact: true }).first().waitFor()
  assert.equal(page.url(), process.argv[2] + '/api-docs')
  await page.getByRole('link', { name: 'Extworks home' }).click()
  await mcpLink.click()
  await page.getByRole('searchbox').waitFor()
  await page.getByRole('link', { name: 'Extworks home' }).click()
  assert.equal(privateRequests.length, 0)
  await page.getByRole('link', { name: 'Log in' }).click()
  await page.route('**/v1/projects/*/icon?*', (route) =>
    route.request().url().includes('/sample-board/')
      ? route.fulfill({
          contentType: 'image/svg+xml',
          body: '<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32"><circle cx="16" cy="16" r="15"/></svg>',
        })
      : route.fulfill({ status: 404 }),
  )
  await page.getByLabel('Access key').fill(process.env.OWNER_TOKEN)
  await click('Log in')
  await page.locator('.summary-metrics').waitFor()
  await page.locator('.trend svg').first().waitFor()
  assert.deepEqual(await page.locator('.big').allTextContents(), ['1', '1', '100.0%', '0.0%'])
  const popup = page.waitForEvent('popup')
  await page.locator('aside .navbottom').getByRole('link', { name: 'API docs' }).click()
  const docs = await popup
  docs.setDefaultTimeout(5000)
  docs.on('pageerror', (err) => errors.push(err.message))
  await docs.getByText('/v1/events', { exact: true }).first().click()
  await docs
    .getByText('Start an extension attempt', { exact: true })
    .first()
    .waitFor({ state: 'attached' })
  await docs.getByText('/v1/projects', { exact: true }).first().waitFor()
  assert.equal(await docs.getByRole('button', { name: 'Try it out' }).count(), 0)
  assert.equal(await docs.locator('.errors-wrapper').count(), 0)
  const spec = docs.waitForEvent('download')
  await docs.getByRole('link', { name: 'Download OpenAPI YAML' }).click()
  assert.equal((await spec).suggestedFilename(), 'openapi.yaml')
  await docs.close()
  const mcpPopup = page.waitForEvent('popup')
  await page.locator('aside .navbottom').getByRole('link', { name: 'MCP docs' }).click()
  const mcpDocs = await mcpPopup
  mcpDocs.setDefaultTimeout(5000)
  mcpDocs.on('pageerror', (err) => errors.push(err.message))
  await mcpDocs.getByText('Connect a client').click()
  await mcpDocs.getByText('codex mcp add extworks --url ' + process.argv[2] + '/mcp').waitFor()
  await mcpDocs.getByText('Claude Code', { exact: true }).waitFor()
  const search = mcpDocs.getByRole('searchbox')
  await search.fill('identifiers:read')
  await mcpDocs.getByText('query_data', { exact: true }).click()
  await mcpDocs.getByText('includeInstallationId', { exact: true }).first().waitFor()
  await search.fill('activity')
  await mcpDocs.getByText('get_report', { exact: true }).click()
  await mcpDocs.getByText('reports:read', { exact: true }).waitFor()
  await mcpDocs.getByRole('heading', { name: 'Account activity and MCP tool calls' }).waitFor()
  await mcpDocs
    .locator('.examples')
    .getByText(/"kind": "activity"/)
    .waitFor()
  await mcpDocs
    .locator('.examples')
    .getByText(/"signed_in": 24/)
    .waitFor()
  await mcpDocs.getByText('Input schema', { exact: true }).click()
  await mcpDocs.getByText('Output schema', { exact: true }).click()
  await mcpDocs.setViewportSize({ width: 375, height: 850 })
  assert.equal(await mcpDocs.evaluate(() => document.documentElement.scrollWidth), 375)
  const json = mcpDocs.waitForEvent('download')
  await mcpDocs.getByRole('link', { name: 'Download JSON' }).click()
  assert.equal((await json).suggestedFilename(), 'mcp.json')
  await mcpDocs.close()
  await page.goto(process.argv[2])
  assert.equal(await docsLink.getAttribute('href'), '/api-docs')
  assert.equal(await mcpLink.getAttribute('href'), '/mcp-docs')
  await page.getByRole('link', { name: 'Open dashboard' }).click()
  await page.locator('.summary-metrics').waitFor()
  await page.waitForFunction(() => document.querySelector('.project img')?.naturalWidth > 0)
  const download = page.waitForEvent('download')
  await click('Export daily totals as CSV')
  assert.equal((await download).suggestedFilename(), 'daily.csv')
  await click('Versions')
  await text('8.1.9')
  await click('Journeys')
  await page.locator('tbody tr').first().click()
  await text('Browser history')
  assert.equal(await page.locator('.timeline').count(), 3)
  await page.keyboard.press('Escape')
  await click('Retention')
  await text('Retention by first goal')
  assert.equal(await page.locator('.big').first().innerText(), '1')
  await click('Events')
  await text('task_saved')
  const legend = page.locator('.legend span')
  const addEvent = page.getByLabel('Add event')
  await page.locator('.trend svg').waitFor()
  assert.equal(await page.locator('.trend').count(), 1)
  await click('Task opened')
  await addEvent.selectOption('only:reminder_enabled')
  await legend.nth(1).waitFor()
  assert.equal(await addEvent.inputValue(), '')
  await page.getByLabel('Compare Task saved').check()
  await legend.nth(2).waitFor()
  assert.deepEqual(await page.locator('.legend strong').allTextContents(), ['1', '2', '1'])
  await page.reload()
  await legend.nth(2).waitFor()
  assert.equal(await page.locator('tr.focused').count(), 3)
  await click('Remove Task saved')
  await legend.nth(2).waitFor({ state: 'hidden' })
  await page.getByPlaceholder('Find event').fill('reminder')
  const eventOnly = page.locator('tbody tr')
  assert.deepEqual((await eventOnly.locator('td').allTextContents()).slice(1, 4), ['2', '—', '—'])
  await eventOnly.locator('summary').click()
  await text('Chrome 8.1.7')
  await text('Firefox 8.1.9')
  await page.setViewportSize({ width: 375, height: 850 })
  await page.waitForFunction(() => document.documentElement.scrollWidth === 375)
  await page.setViewportSize({ width: 1440, height: 900 })
  await click('Filters')
  await page.getByRole('combobox', { name: 'Browser' }).selectOption('Chrome')
  await click('Apply filters')
  await page.locator('.chip').waitFor()
  await page.locator('tr.focused details').waitFor()
  assert.deepEqual(await page.locator('.legend strong').allTextContents(), ['1'])
  assert.equal(await page.locator('tbody tr').count(), 1)
  await click('Clear all')
  await legend.nth(1).waitFor()
  await click('Funnels')
  await page.locator('.funnel').waitFor()
  await page.route('**/reports/overview?*', (route) => route.fulfill({ status: 503 }), { times: 1 })
  await click('Overview')
  await text('Report unavailable')
  assert.equal(await page.locator('.big').count(), 0)
  await click('Retry')
  await page.locator('.summary-metrics').waitFor()
  await text('Live · Today so far')
  const delay = Promise.withResolvers()
  await page.route(
    '**/reports/overview?*',
    async (route) => {
      await delay.promise
      await route.continue()
    },
    { times: 1 },
  )
  await page.reload()
  await text('Loading report')
  await page.locator('.project').click()
  await page.locator('aside .list .letter').first().waitFor()
  await click('Sample Editor')
  await text('No attempts match')
  delay.resolve()
  await page.goBack()
  await page.locator('.summary-metrics').waitFor()
  await click('Use complete days')
  await text('No attempts match')
  await click('Include today')
  await page.locator('.summary-metrics').waitFor()
  await page.locator('.tools .popup button').first().click()
  await click('Today')
  await page.locator('.summary-metrics').waitFor()
  const poll = page.waitForResponse(
    (r) => r.url().includes('/reports/overview?') && r.status() === 304,
    { timeout: 13000 },
  )
  const check = await poll
  assert.match(check.url(), /days=1&includeToday=1/)
  const flow = randomUUID()
  const receipt = await page.request.post(process.argv[2] + '/v1/events', {
    headers: { Origin: 'https://site.test', Authorization: 'Bearer pk_sample-board' },
    data: {
      channel: 'web',
      browser: 'chrome',
      events: [
        {
          event_id: randomUUID(),
          flow_id: flow,
          seq: 1,
          name: 'task_opened',
          occurred_at: new Date().toISOString(),
        },
        {
          event_id: randomUUID(),
          flow_id: flow,
          seq: 2,
          name: 'reminder_enabled',
          occurred_at: new Date().toISOString(),
        },
      ],
    },
  })
  assert.equal(receipt.status(), 200)
  await page.locator('.big').first().filter({ hasText: /^2$/ }).waitFor({ timeout: 9000 })
  await text('1 pending')
  const usage = page
    .locator('section.card')
    .filter({ has: page.getByRole('heading', { name: 'Feature usage' }) })
  const features = usage.locator('.listrow span')
  assert.deepEqual(await features.allTextContents(), ['Reminder enabled'])
  const manual = page.getByLabel('Choose events manually')
  const saveSettings = async () => {
    const refreshed = page.waitForResponse(
      (r) => r.url().endsWith('/v1/projects') && r.request().method() === 'GET',
    )
    await click('Save settings')
    await refreshed
    await page.reload()
    await manual.waitFor()
  }
  await click('Manage projects')
  await manual.check()
  const reminder = page.getByRole('checkbox', { name: 'reminder_enabled' })
  assert.ok(await reminder.isChecked())
  await reminder.uncheck()
  const edited = page.getByRole('checkbox', { name: 'task_edited' })
  await edited.check()
  await saveSettings()
  assert.ok(await edited.isChecked())
  assert.ok(!(await reminder.isChecked()))
  await click('View reports')
  await usage.waitFor()
  assert.deepEqual(await features.allTextContents(), ['Task edited'])
  await click('All events')
  await page
    .locator('tbody code')
    .filter({ hasText: /^reminder_enabled$/ })
    .first()
    .waitFor()
  await click('Reminder enabled')
  await addEvent.selectOption('only:reminder_enabled')
  await legend.nth(1).waitFor()
  assert.deepEqual(await page.locator('.legend strong').allTextContents(), ['1', '2'])
  await click('Manage projects')
  await click('Clear all')
  await saveSettings()
  assert.ok(await manual.isChecked())
  await click('View reports')
  await page.locator('.summary-metrics').waitFor()
  assert.equal(await usage.count(), 0)
  await click('Manage projects')
  await manual.uncheck()
  await saveSettings()
  await click('View reports')
  await usage.waitFor()
  assert.deepEqual(await features.allTextContents(), ['Reminder enabled'])
  await page.locator('.project').click()
  await click('Sample Store')
  await text('Order placed')
  assert.deepEqual(await page.locator('.big').allTextContents(), ['1', '1', '100.0%', '0.0%'])
  assert.equal(await page.getByRole('button', { name: 'Retention', exact: true }).count(), 1)
  await click('Retention')
  await text('Retention by first goal')
  assert.equal(await page.locator('.big').first().innerText(), '1')
  await click('Funnels')
  await text('Conversion funnel')
  await text('Order placed')
  await click('Manage projects')
  await click('Add funnel')
  await page.getByLabel('Funnel name').fill('Review to order')
  await page.getByLabel('Funnel ID').fill('review')
  await page.getByLabel('Step 1', { exact: true }).selectOption('order_reviewed')
  await page.getByLabel('Step 2', { exact: true }).selectOption('order_placed')
  await saveSettings()
  await click('View reports')
  await text('Review to order')
  await click('Funnels')
  await page.getByRole('region', { name: 'Review to order' }).waitFor()
  assert.equal(await page.locator('.funnel').count(), 2)
  await page
    .getByRole('region', { name: 'Review to order' })
    .getByRole('button', { name: 'Overview' })
    .click()
  await page.locator('.stats').waitFor()
  assert.deepEqual(await page.locator('.big').allTextContents(), ['1', '1', '100.0%', '0.0%'])
  assert.ok(
    privateRequests.some((url) => url.includes('project=sample-store') && url.includes('funnel=review')),
  )
  await click('All funnels')
  await page.getByRole('region', { name: 'Order placed' }).waitFor()
  await page.setViewportSize({ width: 375, height: 850 })
  await page.waitForFunction(() => document.documentElement.scrollWidth === 375)
  await page.setViewportSize({ width: 1440, height: 900 })
  await click('Manage projects')
  await page.reload()
  await text('New project')
  const chartRequests = await page.evaluate(() =>
    performance.getEntriesByType('resource').filter((r) => /\/(charts|renderer)-.*\.js$/.test(r.name)),
  )
  assert.equal(chartRequests.length, 0)
  await click('New project')
  await page.getByLabel('Project name').fill('Test service')
  await page.getByLabel('Project ID').fill('test-service')
  await page.getByLabel('Project website').fill('https://brand.test')
  await page.getByLabel('Allowed origins').fill('https://service.test')
  const allTime = page.getByRole('checkbox', { name: /All-time funnel/ })
  assert.ok(!(await allTime.isChecked()))
  await allTime.check()
  await page.getByLabel('Funnel steps').fill('started\ncompleted')
  const extra = page.getByLabel('Additional events')
  await extra.fill('export_requested\nexport_completed')
  await manual.check()
  await extra.fill('export_completed\nexport_failed')
  await click('Create project')
  await text('Project keys')
  assert.ok(await allTime.isChecked())
  assert.ok(await page.getByRole('checkbox', { name: 'export_completed' }).isChecked())
  assert.ok(!(await page.getByRole('checkbox', { name: 'export_failed' }).isChecked()))
  assert.equal(await page.getByLabel('Project website').inputValue(), 'https://brand.test')
  assert.equal(await page.getByLabel('Allowed origins').inputValue(), 'https://service.test')
  const publicKey = page.locator('.fields > code').first()
  const original = await publicKey.innerText()
  assert.match(original, /^pk_/)
  const config = JSON.parse(await page.locator('details pre').textContent())
  assert.equal(config.key, original)
  assert.ok(!('project' in config))
  assert.ok(!('projectId' in config))
  assert.deepEqual(config.origins, ['https://service.test'])
  assert.equal(config.webRetention, false)
  assert.ok(!('allTime' in config))
  assert.ok(!('featureEvents' in config))
  page.on('dialog', (d) => d.accept())
  await click('Rotate public key')
  await page.getByText(original, { exact: true }).waitFor({ state: 'hidden' })
  assert.match(await publicKey.innerText(), /^pk_/)
  await click('Issue server key')
  await text('Copy now')
  await click('Revoke server key')
  await text('Issue server key')
  await page.getByLabel('Project name').fill('Updated service')
  await click('Save settings')
  await text('Updated service')
  await click('View reports')
  await text('No attempts match')
  await text('All time')
  assert.ok(privateRequests.some((url) => url.includes('project=test-service&days=all')))
  for (const reason of ['locked', 'full']) {
    const flow_id = randomUUID()
    const occurred_at = new Date().toISOString()
    const data = {
      channel: 'extension',
      browser: 'chrome',
      version: '1.2.3',
      unlinked: true,
      events: [
        {
          event_id: randomUUID(),
          flow_id,
          seq: 1,
          occurred_at,
          name: 'document_opened',
          props: { input: 'file' },
        },
        { event_id: randomUUID(), flow_id, seq: 2, occurred_at, name: 'edit_failed', props: { reason } },
      ],
    }
    const send = () =>
      page.request.post(process.argv[2] + '/v1/events', {
        data,
        headers: { Authorization: 'Bearer pk_sample-editor' },
      })
    assert.deepEqual(await (await send()).json(), { inserted: 2, duplicates: 0 })
    assert.deepEqual(await (await send()).json(), { inserted: 0, duplicates: 2 })
  }
  await page.locator('.project').click()
  await click('Sample Editor')
  await page.locator('.big').last().waitFor()
  assert.equal(await page.locator('.error-breakdown').count(), 0)
  await click('Manage projects')
  await page.getByText('Event display names', { exact: true }).click()
  await page.getByLabel('Event name for document_opened').fill('Opened a draft')
  await page.getByText('Error names and categories', { exact: true }).click()
  await page.getByLabel('Error name for full').fill('Storage exhausted')
  await page.getByLabel('Category for full').fill('Capacity')
  await page.getByLabel('Category for locked').fill('Access')
  await saveSettings()
  assert.equal(await page.getByLabel('Category for full').inputValue(), 'Capacity')
  assert.equal(await page.getByLabel('Event name for document_opened').inputValue(), 'Opened a draft')
  await click('View reports')
  await text('Opened a draft')
  const breakdown = page.getByRole('region', { name: 'Error breakdown' })
  await breakdown.waitFor()
  assert.equal(await page.locator('.big').last().innerText(), '100.0%')
  assert.deepEqual(await breakdown.locator('summary strong').allTextContents(), ['50.0%', '50.0%'])
  await page.setViewportSize({ width: 375, height: 850 })
  await breakdown.getByText('Capacity').click()
  await page.waitForFunction(() => document.documentElement.scrollWidth === 375)
  await breakdown.getByText('Storage exhausted').click()
  await page.locator('tbody tr').first().waitFor()
  assert.equal(await page.locator('tbody tr').count(), 1)
  assert.match(page.url(), /reason=full/)
  await page.locator('tbody tr').first().click()
  await page.locator('.timeline').getByText('Storage exhausted').waitFor()
  await page.locator('.timeline').getByText('Opened a draft').waitFor()
  await page.keyboard.press('Escape')
  await page.setViewportSize({ width: 1440, height: 900 })
  await click('Manage projects')
  await click('Agent access')
  assert.equal(await docsLink.getAttribute('href'), '/api-docs')
  await page.getByLabel('Agent name').fill('Sample agent')
  await page.getByLabel('All current and future projects').check()
  await page.getByLabel('Change settings with project access').check()
  await click('Grant access')
  await text('Copy this credential now')
  const token = await page.locator('.notice code').innerText()
  const callMCP = (name, args) =>
    page.request.post(process.argv[2] + '/mcp', {
      headers: {
        Authorization: 'Bearer ' + token,
        Accept: 'application/json, text/event-stream',
        'MCP-Protocol-Version': '2025-11-25',
      },
      data: { jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name, arguments: args } },
    })
  await click('Dismiss')
  const project = (await (await callMCP('get_project', { projectId: 'sample-board' })).json()).result
    .structuredContent.data
  const change = (
    await (
      await callMCP('preview_project', {
        operation: 'update',
        projectId: 'sample-board',
        expectedRevision: project.revision,
        set: { enabled: !project.settings.enabled },
      })
    ).json()
  ).result.structuredContent.data
  assert.equal(change.state, 'awaiting_approval')
  await click('Refresh')
  await text('Collection will start or stop.')
  await page.setViewportSize({ width: 375, height: 850 })
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), 375)
  await click('Approve')
  await text('The agent can now apply this change')
  const changeReceipt = (await (await callMCP('update_project', { changeId: change.changeId })).json())
    .result.structuredContent.data
  assert.equal(changeReceipt.revision, project.revision + 1)
  await click('Revoke')
  await text('Access revoked.')
  assert.equal((await callMCP('list_projects', {})).status(), 401)
  await click('Log out')
  await page.getByRole('link', { name: 'Log in' }).waitFor()
  assert.equal((await page.request.get(process.argv[2] + '/mcp.json')).status(), 200)
  assert.equal((await page.request.get(process.argv[2] + '/v1/reports/events')).status(), 401)
  assert.deepEqual(errors, [])
} finally {
  await browser.close()
}
