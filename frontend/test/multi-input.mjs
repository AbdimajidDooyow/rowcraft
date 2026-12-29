import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

export async function verifyMultiInput(page, choose, waitForVersion) {
  const button = name => page.getByRole('button', { name, exact: true })
  const enter = name => button(name).and(page.locator(':enabled')).press('Enter')
  const box = name => page.getByRole('combobox', { name, exact: true })
  const monitor = page.getByRole('region', { name: 'Run monitor' })
  const fixture = side => readFileSync(new URL(
    '../../backend/internal/studio/testdata/comparison/' + side + '.csv', import.meta.url), 'utf8')
  async function upload(name, csv) {
    await enter('Import CSV')
    await choose(name + '.csv', csv)
    await enter('Inspect CSV')
    const saved = page.waitForResponse(response => response.request().method() === 'POST' && new URL(response.url()).pathname.endsWith('/datasets'))
    await enter('Confirm import')
    await page.getByText('Saved ' + name + ' · Version 1').waitFor()
    return (await saved).json()
  }
  async function labelOf(select, prefix) {
    const options = await box(select).locator('option').allTextContents()
    const label = options.find(o => o.startsWith(prefix + ' · v1 ·'))
    assert.ok(label, 'missing catalog binding for ' + prefix)
    return label
  }
  async function keys() {
    await enter('Add key pair')
    await box('Left key 1').press('Home')
    await box('Left key 1').press('ArrowDown')
    await box('Right key 1').press('Home')
    await box('Right key 1').press('ArrowDown')
  }
  async function save(n) {
    await enter('Save revision')
    await page.getByText('Revision ' + n, { exact: true }).waitFor()
  }
  async function run(n) {
    await enter('Run pipeline')
    await button('Open output v' + n).waitFor()
  }
  async function source(n) {
    await enter('Open output v' + n)
    await waitForVersion(n)
    await page.locator('.explorer > .source summary').first().press('Enter')
  }
  async function newGraph(name) {
    await enter('Pipelines')
    await enter('New pipeline')
    await page.getByText('New draft', { exact: true }).waitFor()
    await page.getByLabel('Pipeline name').fill(name)
    await enter('+ Combine inputs')
  }

  const after = await upload('after', fixture('after'))
  await upload('before', fixture('before'))
  await newGraph('Compare releases')
  await box('Bind Reference to').selectOption({ label: await labelOf('Bind Reference to', 'after') })
  await box('Operation').press('End')
  assert.equal(await box('Operation').inputValue(), 'compare')
  await box('Right table input').press('Home')
  await page.getByText('Connect every input and operation to the output.', { exact: true }).waitFor()
  await box('Right table input').press('End')
  await keys()
  for (const width of [360, 1200]) {
    await page.setViewportSize({ width, height: 800 })
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true)
    await page.locator('.canvas .block.combine').waitFor()
    if (process.env.ROWCRAFT_SCREENSHOTS) await page.screenshot({ path: '../tmp/comparison-' + width + '.png', fullPage: true })
  }
  await save(1)
  const reference = box('Bind Reference to')
  const beforeLabel = await labelOf('Bind Reference to', 'before')
  const afterLabel = await labelOf('Bind Reference to', 'after')
  const mismatch = page.getByRole('alert').filter({ hasText: 'Incompatible schema' })
  await reference.selectOption({ label: beforeLabel })
  await mismatch.waitFor()
  assert.equal(await button('Run pipeline').isDisabled(), true)

  const preview = '**/datasets/' + after.dataset + '/versions/1/preview'
  let release, received
  const hold = new Promise(resolve => { release = resolve })
  const intercepted = new Promise(resolve => { received = resolve })
  await page.route(preview, async route => {
    const response = await route.fetch()
    received()
    await hold
    await route.fulfill({ response })
  }, { times: 1 })
  await reference.selectOption({ label: afterLabel })
  await intercepted
  await reference.selectOption({ label: beforeLabel })
  await mismatch.waitFor()
  const delayed = page.waitForResponse(preview)
  release()
  await (await delayed).finished()
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
  assert.ok(await mismatch.isVisible(), 'a stale schema must not replace the current binding')
  assert.equal(await button('Run pipeline').isDisabled(), true)
  await reference.selectOption({ label: afterLabel })
  await run(2)
  const totals = monitor.locator('.diff-counts')
  assert.deepEqual(await totals.locator('dt').allTextContents(), ['Added', 'Removed', 'Changed', 'Unchanged'])
  assert.deepEqual(await totals.locator('dd').allTextContents(), ['1', '1', '1', '1'])
  const digest = await monitor.locator('code').last().textContent()
  assert.match(digest, /^[a-f0-9]{64}$/)
  await source(2)
  await page.getByRole('cell', { name: 'changed', exact: true }).waitFor()
  assert.deepEqual(await page.locator('tbody td:first-of-type').allTextContents(), ['unchanged', 'changed', 'removed', 'added'])
  await enter('Open pipeline revision 1')
  await button('Open output v2').waitFor()

  await enter('3. Compare by key · Succeeded')
  await box('Operation').press('Home')
  await keys()
  await save(2)
  await run(3)
  await source(3)
  await page.getByRole('cell', { name: 'updated', exact: true }).waitFor()
  assert.equal(await page.locator('tbody tr').count(), 2)
  await enter('Open second input after v1')
  await page.waitForFunction(() => document.querySelector('nav[aria-label="Datasets"] [aria-current=true] strong')?.textContent === 'after')
  await waitForVersion(1)
  await page.getByRole('cell', { name: 'new', exact: true }).waitFor()
  await page.getByRole('navigation', { name: 'Datasets' }).getByRole('button', { name: /^before / }).press('Enter')
  await waitForVersion(3)
  await page.locator('.explorer > .source summary').first().press('Enter')
  await enter('Open input v1')
  await waitForVersion(1)
  await page.getByRole('cell', { name: 'old', exact: true }).waitFor()

  await enter('Pipelines')
  await page.getByText('Revision 2', { exact: true }).waitFor()
  await enter('3. Join · Succeeded')
  await box('Operation').press('Home')
  await box('Operation').press('ArrowDown')
  await enter('Match column names')
  await save(3)
  await run(4)
  await source(4)
  await page.getByText('1–6 of 6 rows', { exact: true }).waitFor()
  await enter('Open pipeline revision 3')
  await button('Open output v4').waitFor()
  await box('Revision history').selectOption({ label: (await box('Revision history').locator('option').allTextContents())
    .find(label => label.startsWith('Compare releases · r1 ·')) })
  await page.getByText('Revision 1', { exact: true }).waitFor()
  await run(5)
  assert.equal(await monitor.locator('code').last().textContent(), digest)
  await enter('← Datasets')
  await waitForVersion(4)

  await upload('repeated', 'id,label\n' + '01,duplicate\n'.repeat(300))
  await newGraph('Reject expansion')
  await box('Bind Reference to').selectOption({ label: await labelOf('Bind Reference to', 'repeated') })
  await keys()
  await box('Duplicate keys').press('End')
  await save(1)
  await enter('Run pipeline')
  await monitor.getByRole('alert').filter({ hasText: 'output row or cell limit' }).waitFor()
  await enter('Review failed node')
  assert.equal(await page.evaluate(() => document.activeElement.textContent), 'Join')
  await enter('← Datasets')
  await waitForVersion(1)
  assert.equal(await box('Dataset version').locator('option').count(), 1)
}
