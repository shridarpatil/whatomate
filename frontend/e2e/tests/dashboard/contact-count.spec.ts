import { test, expect, type Page } from '@playwright/test'
import { loginAsAdmin } from '../../helpers'

test.use({ headless: true })

async function csrfHeaders(page: Page) {
  const token = (await page.context().cookies()).find(cookie => cookie.name === 'whm_csrf')?.value
  if (!token) throw new Error('Missing CSRF cookie')
  return { 'X-CSRF-Token': token }
}

test.beforeEach(async ({ page }) => {
  await loginAsAdmin(page)
  await page.goto('/')
})

test('current total and boolean filters persist without a misleading comparison', async ({ page }) => {
  const name = `Contact total ${Date.now()}`
  const dialog = page.getByRole('dialog')
  const card = page.getByTestId('dashboard-widget').filter({ has: page.getByRole('heading', { name, exact: true }) })
  let id = ''
  try {
    await page.getByRole('button', { name: 'Add Widget' }).click()
    await dialog.getByLabel('Widget Name').fill(name)
    await dialog.getByLabel('Data Source').selectOption('contacts')
    await expect(dialog.getByLabel('Contact count mode')).toHaveValue('activity')
    await expect(dialog.getByText('Counts contacts with message activity in the dashboard date range.')).toBeVisible()
    await expect(dialog.getByLabel('Show % change')).toBeVisible()
    await dialog.getByLabel('Contact count mode').selectOption('current_total')
    await expect(dialog.getByText('Counts all matching contacts now. Ignores the dashboard date range.')).toBeVisible()
    await expect(dialog.getByLabel('Show % change')).toHaveCount(0)
    await dialog.getByRole('button', { name: 'Add Filter' }).click()
    await dialog.getByLabel('Field', { exact: true }).selectOption('marketing_opt_out')
    await expect(dialog.getByLabel('Value', { exact: true })).toHaveValue('true')
    await expect(dialog.getByLabel('Operator', { exact: true }).locator('option:not([disabled])')).toHaveText(['Equals', 'Not Equals'])
    const created = page.waitForResponse(response => response.url().endsWith('/api/widgets') && response.request().method() === 'POST')
    await dialog.getByRole('button', { name: 'Create', exact: true }).click()
    const response = await created
    expect(response.ok()).toBeTruthy()
    const widget = (await response.json()).data
    id = widget.id
    expect(widget.config.count_mode).toBe('current_total')
    expect(widget.filters).toEqual([{ field: 'marketing_opt_out', operator: 'equals', value: 'true' }])
    await expect(card.locator('[data-widget-change]')).toHaveCount(0)

    const patched = await page.request.put(`/api/widgets/${id}`, {
      headers: await csrfHeaders(page),
      data: { show_change: true, config: { ...widget.config, custom: { retained: true } } },
    })
    expect(patched.ok()).toBeTruthy()
    await page.reload()
    await expect(card.getByText('Current total', { exact: true })).toBeVisible()
    await expect(card.locator('[data-widget-change]')).toHaveCount(0)
    await card.getByRole('button', { name: 'Edit widget', exact: true }).click()
    await expect(dialog.getByLabel('Contact count mode')).toHaveValue('current_total')
    await expect(dialog.getByLabel('Value', { exact: true })).toHaveValue('true')
    await dialog.getByLabel('Contact count mode').selectOption('activity')
    await dialog.getByLabel('Value', { exact: true }).selectOption('false')
    await dialog.getByRole('button', { name: 'Cancel', exact: true }).click()
    await expect(card.getByText('Current total', { exact: true })).toBeVisible()
    await expect(card.locator('[data-widget-change]')).toHaveCount(0)

    await card.getByRole('button', { name: 'Edit widget', exact: true }).click()
    await expect(dialog.getByLabel('Contact count mode')).toHaveValue('current_total')
    await expect(dialog.getByLabel('Value', { exact: true })).toHaveValue('true')
    await dialog.getByLabel('Contact count mode').selectOption('activity')
    await dialog.getByLabel('Value', { exact: true }).selectOption('false')
    await dialog.getByLabel('Operator', { exact: true }).selectOption('not_equals')
    await expect(dialog.getByLabel('Show % change')).toBeChecked()
    const updated = page.waitForResponse(response => response.url().endsWith(`/api/widgets/${id}`) && response.request().method() === 'PUT')
    await dialog.getByRole('button', { name: 'Update', exact: true }).click()
    const updateResponse = await updated
    expect(updateResponse.ok()).toBeTruthy()
    const saved = (await updateResponse.json()).data
    expect(saved.config).toEqual({ count_mode: 'activity', custom: { retained: true } })
    expect(saved.filters).toEqual([{ field: 'marketing_opt_out', operator: 'not_equals', value: 'false' }])
    await page.reload()
    await expect(card.locator('[data-widget-change]')).toBeVisible()
    await card.getByRole('button', { name: 'Edit widget', exact: true }).click()
    await expect(dialog.getByLabel('Contact count mode')).toHaveValue('activity')
    await expect(dialog.getByLabel('Value', { exact: true })).toHaveValue('false')
    await expect(dialog.getByLabel('Operator', { exact: true })).toHaveValue('not_equals')
  } finally {
    if (id) expect((await page.request.delete(`/api/widgets/${id}`, { headers: await csrfHeaders(page) })).ok()).toBeTruthy()
  }
})

for (const scenario of [
  { label: 'Data source', value: 'messages' },
  { label: 'Metric', value: 'avg' },
  { label: 'Display type', value: 'chart' },
]) {
  test(`switching ${scenario.label} clears incompatible current total mode`, async ({ page }) => {
    const name = `Contact total ${scenario.label} ${Date.now()}`
    const dialog = page.getByRole('dialog')
    const card = page.getByTestId('dashboard-widget').filter({ has: page.getByRole('heading', { name, exact: true }) })
    let id = ''
    try {
      await page.getByRole('button', { name: 'Add Widget' }).click()
      await dialog.getByLabel('Widget Name').fill(name)
      await dialog.getByLabel('Data Source').selectOption('contacts')
      await dialog.getByLabel('Contact count mode').selectOption('current_total')
      const created = page.waitForResponse(response => response.url().endsWith('/api/widgets') && response.request().method() === 'POST')
      await dialog.getByRole('button', { name: 'Create', exact: true }).click()
      const response = await created
      expect(response.ok()).toBeTruthy()
      id = (await response.json()).data.id
      await card.getByRole('button', { name: 'Edit widget', exact: true }).click()
      await dialog.getByRole('combobox', { name: scenario.label, exact: scenario.label !== 'Data source' }).selectOption(scenario.value)
      await expect(dialog.getByLabel('Contact count mode')).toHaveCount(0)
      const updated = page.waitForResponse(response => response.url().endsWith(`/api/widgets/${id}`) && response.request().method() === 'PUT')
      await dialog.getByRole('button', { name: 'Update', exact: true }).click()
      const updateResponse = await updated
      expect(updateResponse.ok()).toBeTruthy()
      expect((await updateResponse.json()).data.config).not.toHaveProperty('count_mode')
      await expect(dialog).not.toBeVisible()
    } finally {
      if (id) expect((await page.request.delete(`/api/widgets/${id}`, { headers: await csrfHeaders(page) })).ok()).toBeTruthy()
    }
  })
}
