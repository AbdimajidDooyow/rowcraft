import assert from 'node:assert/strict'
import { verifyPipelines } from './pipelines.mjs'
import { verifyMultiInput } from './multi-input.mjs'

export async function verifyDatasets(page) {
  const button = name => page.getByRole('button', { name, exact: true })
  const enter = name => button(name).and(page.locator(':enabled')).press('Enter')
  const waitForVersion = version => page.waitForFunction(expected =>
    document.querySelector('select[aria-label="Dataset version"]')?.value === String(expected), version)
  // Wait for the held request itself. Unrelated API traffic may never settle.
  async function deliverDelayed(pattern, release) {
    const pending = page.waitForResponse(pattern)
    release()
    const response = await pending
    assert.equal(response.status(), 200)
    await response.finished()
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
  }
  const choose = async (name, csv) => {
    const [picker] = await Promise.all([page.waitForEvent('filechooser'), enter('Choose file')])
    await picker.setFiles({ name, mimeType: 'text/csv', buffer: Buffer.from(csv) })
  }
  const rows = Array.from({ length: 23 }, (_, i) =>
    [String(i + 1).padStart(4, '0'), i % 2, ['"two,\nlines"', '\\N', ''][i] ?? 'alpha'].join(','))
  const csv = 'id,group,note\n' + rows.join('\n')
  await enter('New project')
  await page.getByLabel('Project name').fill('Exploration')
  await enter('Create project')
  await enter('Open datasets')
  await choose('bad.csv', 'id,note\n1')
  await enter('Inspect CSV')
  await page.getByRole('alert').filter({ hasText: 'Line 2' }).waitFor()
  await enter('Cancel')
  await enter('Import CSV')
  await choose('orders.csv', csv)
  await enter('Inspect CSV')
  await page.getByText('Preview · First 5 of 23 rows').waitFor()
  assert.equal(await page.getByLabel('Type for id').inputValue(), 'text')
  // Simulate a lost acknowledgement after the server committed.
  const route = '**/projects/*/datasets'
  await page.route(route, async intercepted => {
    const response = await intercepted.fetch()
    assert.equal(response.status(), 201)
    await intercepted.abort()
  }, { times: 1 })
  await enter('Confirm import')
  await page.getByRole('alert').filter({ hasText: 'interrupted' }).waitFor()
  await enter('Confirm import')
  const versions = page.getByLabel('Dataset version')
  await versions.waitFor()
  await page.getByText('0001', { exact: true }).waitFor()
  assert.equal(await versions.locator('option').count(), 1)
  assert.equal(await page.locator('tbody tr').first().locator('td').last().textContent(), 'two,\nlines')
  await page.getByText('Null', { exact: true }).waitFor()
  await page.getByText('Empty', { exact: true }).waitFor()
  await page.getByRole('button', { name: /^group/ }).press('Enter')
  await page.getByText('0019', { exact: true }).waitFor()
  const ids = []
  for (const id of ['0001','0021','0018']) {
    if (ids.length) await enter('Next')
    await page.locator('tbody tr').first().getByText(id, { exact: true }).waitFor()
    ids.push(...await page.locator('tbody td:first-of-type').allTextContents())
  }
  assert.equal(new Set(ids).size, 23)
  assert.equal(ids.length, 23)
  await page.getByLabel('Filter rows').fill('LINES')
  await enter('Filter')
  await page.getByText('1–1 of 1 rows').waitFor()
  await enter('Replace CSV')
  const transfer = await page.evaluateHandle(() => {
    const files = new DataTransfer()
    files.items.add(new File(['id;price\n0099;4.50'], 'new.csv', { type: 'text/csv' }))
    return files
  })
  await page.locator('.drop').dispatchEvent('drop', { dataTransfer: transfer })
  await enter('Inspect CSV')
  await page.getByText(/semicolon delimiter/).waitFor()
  await enter('Save new version')
  await versions.waitFor()
  await page.getByText('0099', { exact: true }).waitFor()
  await versions.selectOption('1')
  await page.getByText('0001', { exact: true }).waitFor()
  await enter('Quality profile')
  await page.getByText('No profile yet').waitFor()
  await page.route('**/versions/1/profiles', async route => {
    assert.equal((await route.fetch()).status(), 202)
    await route.abort()
  }, { times: 1 })
  await enter('Run profile')
  await enter('Retry')
  await page.getByText('Profile complete').waitFor()
  await page.getByText(/All 23 rows/).waitFor()
  await enter('group')
  await page.getByText('Mean (rounded)').waitFor()
  const note = page.getByRole('table', { name: 'Column statistics' }).getByRole('row').filter({ hasText: 'note' })
  assert.deepEqual(await note.locator('td').allTextContents(), ['text','3','19','1','1','0','0'])
  for (const width of [360, 1200]) {
    await page.setViewportSize({ width, height: 800 })
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true)
  }
  let release
  const held = new Promise(resolve => { release = resolve })
  let intercepted
  const started = new Promise(resolve => { intercepted = resolve })
  await page.route('**/versions/1/profiles', async route => {
    const response = await route.fetch()
    intercepted()
    await held
    await route.fulfill({ response })
  }, { times: 1 })
  await enter('Rows')
  await enter('Quality profile')
  await started
  await versions.selectOption('2')
  await enter('Quality profile')
  await page.getByText('No profile yet').waitFor()
  await deliverDelayed('**/versions/1/profiles', release)
  assert.equal(await page.getByText('Profile complete').count(), 0)
  await enter('Rows')
  await page.getByText('0099', { exact: true }).waitFor()
  for (const width of [360, 1200]) {
    await page.setViewportSize({ width, height: 800 })
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true)
  }
  await versions.selectOption('1')
  await enter('Transform')
  await page.getByText('note · Convert empty strings to null').waitFor()
  await enter('Dismiss')
  await page.getByText('No more suggestions for this draft.').waitFor()
  assert.equal(await page.getByRole('combobox', { name: 'Operation', exact: true }).count(), 0)
  await enter('New draft')
  await enter('Accept')
  const operation = page.getByRole('combobox', { name: 'Operation', exact: true })
  assert.equal(await operation.inputValue(), 'missing')
  const preview = page.getByRole('region', { name: 'Preview after cleaning' })
  await preview.waitFor()
  assert.equal(await preview.getByText('Null', { exact: true }).count(), 2)
  for (const width of [360, 1200]) {
    await page.setViewportSize({ width, height: 800 })
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true)
  }
  const missing = page.getByRole('combobox', { name: 'Missing values', exact: true })
  let resumeReview, received
  const pause = new Promise(resolve => { resumeReview = resolve })
  const pending = new Promise(resolve => { received = resolve })
  await page.route('**/versions/1/review', async route => {
    const response = await route.fetch()
    received()
    await pause
    await route.fulfill({ response })
  }, { times: 1 })
  await missing.selectOption('drop')
  await pending
  await missing.selectOption('empty_to_null')
  await preview.waitFor()
  await deliverDelayed('**/versions/1/review', resumeReview)
  assert.equal(await preview.getByText('Null', { exact: true }).count(), 2)
  await enter('+ Add step')
  await operation.last().selectOption('deduplicate')
  await page.getByRole('checkbox', { name: 'id', exact: true }).press('Space')
  await page.getByRole('checkbox', { name: 'note', exact: true }).press('Space')
  await page.getByText(/2 kept · 21 removed/).waitFor()
  await page.route('**/versions/1/transforms', async route => {
    assert.equal((await route.fetch()).status(), 202)
    await route.abort()
  }, { times: 1 })
  await enter('Run transformations')
  await enter('Retry')
  await enter('Open version 3')
  await waitForVersion(3)
  await page.getByText('1–2 of 2 rows').waitFor()
  await page.locator('.source summary').first().press('Enter')
  const digest = await page.locator('.explorer > .source > p > code').first().textContent()
  assert.match(digest, /^[a-f0-9]{64}$/)
  await enter('Open input v1')
  await waitForVersion(1)
  await page.getByText('0001', { exact: true }).waitFor()
  await enter('Transform')
  await enter('Load run steps')
  await preview.waitFor()
  await enter('Run transformations')
  await page.getByText('Replay verified · Matches version 3').waitFor()
  await enter('Open version 4')
  await waitForVersion(4)
  await page.getByText('1–2 of 2 rows').waitFor()
  assert.equal(await page.locator('.explorer > .source > p > code').first().textContent(), digest)
  assert.equal(await versions.locator('option').count(), 4)
  await verifyPipelines(page, choose, waitForVersion)
  await verifyMultiInput(page, choose, waitForVersion)
  await enter('← Projects')
  await enter('Delete')
  await enter('Confirm deletion')
  await page.getByText('No projects yet').waitFor()
}
