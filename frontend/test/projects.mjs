import assert from 'node:assert/strict'
import { chromium } from 'playwright-core'
import { preview } from 'vite'
import { verifyDatasets } from './datasets.mjs'

const server = await preview({
  preview: { host: '127.0.0.1', port: 0, proxy: { '/api': process.env.TEST_API } },
})
const browser = await chromium.launch({ channel: 'chrome' })
const button = (page, name) => page.getByRole('button', { name, exact: true })
const name = page => page.getByLabel('Project name')
async function login(width) {
  const page = await browser.newPage({ viewport: { width, height: 780 } })
  page.setDefaultTimeout(8000)
  await page.goto(server.resolvedUrls.local[0])
  await page.getByLabel('Sign-in key').waitFor()
  await page.keyboard.press('Tab')
  assert.equal(await page.evaluate(() => document.activeElement.id), 'key')
  await page.keyboard.insertText(process.env.TEST_KEY)
  await page.keyboard.press('Enter')
  await button(page, 'New project').waitFor()
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true)
  return page
}

try {
  const first = await login(1200)
  const picker = first.getByLabel('Workspace', { exact: true })
  await picker.selectOption({ label: 'shared' })
  await first.getByText('No projects yet').waitFor()
  assert.equal(await button(first, 'New project').count(), 0)
  await picker.selectOption({ label: 'demo' })
  await button(first, 'New project').press('Enter')
  await name(first).fill('Quarterly results')
  await name(first).press('Enter')
  await first.getByText('Quarterly results').waitFor()
  const second = await login(360)
  for (const page of [first, second]) await button(page, 'Rename').click()
  await name(first).fill('First edit')
  await name(first).press('Enter')
  await first.getByText('First edit').waitFor()
  await name(second).fill('My draft')
  await name(second).press('Enter')
  await second.getByText(/changed elsewhere/).waitFor()
  await button(second, 'Load latest').click()
  await button(second, 'Save changes').waitFor()
  assert.equal(await name(second).inputValue(), 'My draft')
  await button(second, 'Save changes').click()
  await second.getByText('Revision 3').waitFor()
  await button(second, 'Delete').click()
  await button(second, 'Confirm deletion').click()
  await second.getByText('No projects yet').waitFor()
  await verifyDatasets(second)
  await button(second, 'Sign out').click()
  await button(second, 'Sign in').waitFor()
  assert.equal(await second.evaluate(() => localStorage.length + sessionStorage.length), 0)
} finally {
  await browser.close()
  await server.close()
}
