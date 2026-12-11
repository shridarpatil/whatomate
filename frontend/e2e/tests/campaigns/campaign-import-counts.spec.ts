import { test, expect } from '@playwright/test'

const campaign = {
  id: 'import-counts',
  name: 'Import counts',
  status: 'draft',
  total_recipients: 2,
  sent_count: 0,
  delivered_count: 0,
  read_count: 0,
  failed_count: 0,
}

test.beforeEach(async ({ page }) => {
  const user = {
    id: 'import-user',
    email: 'import@example.test',
    full_name: 'Import tester',
    organization_id: 'import-org',
    role: {
      name: 'admin',
      permissions: [{ resource: 'campaigns', action: 'read' }],
    },
  }
  await page.addInitScript(user => {
    localStorage.setItem('user', JSON.stringify(user))
    localStorage.setItem('locale', 'en')
  }, user)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    let data: object = {}
    if (path === '/api/me') data = user
    else if (path === `/api/campaigns/${campaign.id}`) data = campaign
    else if (path === `/api/campaigns/${campaign.id}/recipients`) data = { recipients: [], total: 2 }
    else if (path === '/api/accounts') data = { accounts: [] }
    else if (path === '/api/me/organizations') data = { organizations: [] }
    await route.fulfill({ json: { data } })
  })
})

for (const mode of ['manual', 'csv']) {
  for (const [added, skipped] of [[0, 2], [1, 1], [2, 0]]) {
    test(`${mode} import reports ${added} added and ${skipped} duplicates skipped`, async ({ page }) => {
      await page.route(`**/api/campaigns/${campaign.id}/recipients/import`, async route => {
        expect(route.request().method()).toBe('POST')
        expect(route.request().postDataJSON().recipients).toHaveLength(2)
        await route.fulfill({
          json: { data: { added_count: added, skipped_count: skipped, total_recipients: 2 + added } },
        })
      })
      await page.goto(`/campaigns/${campaign.id}`, { waitUntil: 'domcontentloaded' })
      await page.getByRole('button', { name: /^Add Recipients$/i }).first().click()
      const dialog = page.locator('dialog[open]')
      if (mode === 'csv') {
        await dialog.getByRole('tab', { name: /^CSV Upload$/i }).click()
        await dialog.locator('input[type=file]').setInputFiles({
          name: 'recipients.csv',
          mimeType: 'text/csv',
          buffer: Buffer.from('phone_number,name\n+15551230001,Alice\n+15551230002,Bob\n'),
        })
      } else {
        await dialog.locator('textarea').fill('+15551230001, Alice\n+15551230002, Bob')
      }
      await dialog.getByRole('button', {
        name: mode === 'csv' ? /^Import CSV$/i : /^Add Recipients$/i,
      }).click()
      await expect(dialog).toBeHidden()
      await expect(page.getByText(`Added ${added} recipients, skipped ${skipped} duplicates`, {
        exact: true,
      })).toBeVisible()
    })
  }
}
