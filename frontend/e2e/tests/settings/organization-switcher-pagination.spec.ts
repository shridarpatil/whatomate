import { test, expect, type Page } from '@playwright/test'

const orgs = Array.from({ length: 60 }, (_, i) => {
  const name = `Org ${String(i + 1).padStart(2, '0')}`
  return { organization_id: name, name, slug: name, role_name: 'admin', is_default: i === 0 }
})
// Sorts onto page two.
const active = 'Org 55'

/** Mocks the API and returns the query strings sent to the memberships endpoint. */
async function mockApi(page: Page, beforeFirstPage: () => Promise<void> = async () => {}) {
  const requests: string[] = []
  const user = {
    id: 'switcher-user',
    email: 'switcher@example.test',
    full_name: 'Switcher tester',
    organization_id: active,
    role: { name: 'agent', permissions: [] },
  }
  await page.addInitScript(user => {
    localStorage.setItem('user', JSON.stringify(user))
    localStorage.setItem('locale', 'en')
  }, user)
  await page.route('**/api/**', async route => {
    const url = new URL(route.request().url())
    let data: object = {}
    if (url.pathname === '/api/me') data = user
    else if (url.pathname === '/api/organizations/current') data = { id: active, name: active }
    else if (url.pathname === '/api/me/organizations') {
      requests.push(url.search)
      const search = (url.searchParams.get('search') ?? '').toLowerCase()
      const current = Number(url.searchParams.get('page') ?? 1)
      const limit = Number(url.searchParams.get('limit') ?? 50)
      const matches = orgs.filter(o => o.name.toLowerCase().includes(search))
      if (!search) await beforeFirstPage()
      data = {
        organizations: matches.slice((current - 1) * limit, current * limit),
        total: matches.length,
        page: current,
        limit,
      }
    }
    await route.fulfill({ json: { data } })
  })
  return requests
}

function switcher(page: Page) {
  const root = page.locator('aside [data-testid="org-switcher"]')
  const list = root.locator('.picker-list')
  return {
    trigger: root.locator('[data-org-trigger]'),
    search: root.getByRole('searchbox'),
    items: list.getByRole('menuitem'),
    org: (name: string) => list.getByRole('menuitem', { name, exact: true }),
    loadMore: list.getByRole('menuitem', { name: 'Load more' }),
  }
}

test.describe('Organization switcher pagination', () => {
  test('names the active organization even when it is not on the first page', async ({ page }) => {
    await mockApi(page)
    await page.goto('/profile')
    const menu = switcher(page)

    await expect(menu.trigger).toContainText(active)
    await menu.trigger.click()
    await expect(menu.org('Org 50')).toBeVisible()
    await expect(menu.org(active)).toHaveCount(0)
  })

  test('searches on the server and shows no old results afterwards', async ({ page }) => {
    let held = Promise.resolve()
    const requests = await mockApi(page, async () => { await held })
    await page.goto('/profile')
    const menu = switcher(page)
    await menu.trigger.click()
    await expect(menu.org('Org 01')).toBeVisible()
    requests.length = 0

    await menu.search.pressSequentially('Org 5', { delay: 30 })
    await expect(menu.items).toHaveCount(10)
    await expect(menu.org('Org 59')).toBeVisible()
    await page.waitForTimeout(500) // longer than the debounce
    expect(requests.map(q => new URLSearchParams(q).get('search'))).toEqual(['Org 5'])

    await menu.search.fill('')
    await expect(menu.org('Org 01')).toBeVisible()
    await expect(menu.items).toHaveCount(51) // 50 orgs and "Load more"

    await menu.search.fill('Org 5')
    await expect(menu.items).toHaveCount(10)
    // Hold back the reload, so only what the client already has can show.
    let release!: () => void
    held = new Promise<void>(resolve => { release = resolve })
    await menu.trigger.click()
    await expect(menu.search).toBeHidden()
    await menu.trigger.click()
    await expect(menu.search).toHaveValue('')
    await expect(menu.items).toHaveCount(51)
    await expect(menu.org('Org 01')).toBeVisible()
    release()
  })

  test('loads the next page from the keyboard and focuses its first organization', async ({ page }) => {
    const requests = await mockApi(page)
    await page.goto('/profile')
    const menu = switcher(page)
    await menu.trigger.click()

    await menu.org('Org 01').focus()
    await page.keyboard.press('End')
    await expect(menu.loadMore).toBeFocused()
    await page.keyboard.press('Enter')

    await expect(menu.org('Org 51')).toBeFocused()
    await expect(menu.items).toHaveCount(60)
    await expect(menu.loadMore).toHaveCount(0)
    expect(new URLSearchParams(requests.at(-1)).get('page')).toBe('2')
  })
})
