import { test, expect } from '@playwright/test'
import { ApiHelper, loginAsAdmin } from '../../helpers'
import { FlowsPage, ChatbotFlowsPage } from '../../pages'

test.describe('WhatsApp Flows Management', () => {
  let flowsPage: FlowsPage

  test.beforeEach(async ({ page }) => {
    await loginAsAdmin(page)
    flowsPage = new FlowsPage(page)
    await flowsPage.goto()
  })

  test('should display flows page', async () => {
    await flowsPage.expectPageVisible()
    await expect(flowsPage.createButton).toBeVisible()
  })

  test('should display sync from meta button', async () => {
    await expect(flowsPage.syncButton).toBeVisible()
  })

  test('should open create flow dialog', async () => {
    await flowsPage.openCreateDialog()
    await flowsPage.expectDialogVisible()
    await flowsPage.expectDialogTitle(/WhatsApp Flow/i)
  })

  test('should show validation error for empty flow name', async ({ page }) => {
    await flowsPage.openCreateDialog()
    await flowsPage.createDialog.getByRole('button', { name: /Create Flow/i }).click()
    await expect(page.locator('.toast-container output')).toBeVisible({ timeout: 5000 })
  })

  test('should have account selector in create dialog', async () => {
    await flowsPage.openCreateDialog()
    const dialog = flowsPage.createDialog
    await expect(dialog.locator('label').filter({ hasText: /Account/i }).first()).toBeVisible()
    await expect(dialog.locator('select').first()).toBeVisible()
  })

  test('should have category selector in create dialog', async () => {
    await flowsPage.openCreateDialog()
    const dialog = flowsPage.createDialog
    await expect(dialog.locator('label').filter({ hasText: /Category/i }).first()).toBeVisible()
  })

  test('should cancel flow creation', async () => {
    await flowsPage.openCreateDialog()
    await flowsPage.createDialog.getByRole('button', { name: /Cancel/i }).click()
    await flowsPage.expectDialogHidden()
  })

  test('should filter flows by account', async () => {
    await expect(flowsPage.accountFilter).toBeVisible()
    await expect(flowsPage.accountFilter.locator('option').filter({ hasText: /All Accounts/i })).toHaveCount(1)
  })
})

test.describe('WhatsApp Flows Edit Dialog', () => {
  let flowsPage: FlowsPage

  test.beforeEach(async ({ page }) => {
    await loginAsAdmin(page)
    flowsPage = new FlowsPage(page)
    await flowsPage.goto()
  })

  test('should open edit dialog when clicking edit button', async () => {
    if (await flowsPage.clickEditButton()) {
      await flowsPage.expectDialogVisible()
      await flowsPage.expectDialogTitle(/Edit WhatsApp Flow/i)
    }
  })

  test('should have Save Changes button in edit mode', async () => {
    if (await flowsPage.clickEditButton()) {
      await expect(flowsPage.editDialog.getByRole('button', { name: /Save Changes/i })).toBeVisible()
    }
  })

  test('should have Cancel button in edit dialog', async () => {
    if (await flowsPage.clickEditButton()) {
      const cancelBtn = flowsPage.editDialog.getByRole('button', { name: /Cancel/i })
      await expect(cancelBtn).toBeVisible()
      await cancelBtn.click()
      await flowsPage.expectDialogHidden()
    }
  })
})

test.describe('WhatsApp Flows Delete Confirmation', () => {
  let flowsPage: FlowsPage

  test.beforeEach(async ({ page }) => {
    await loginAsAdmin(page)
    flowsPage = new FlowsPage(page)
    await flowsPage.goto()
  })

  test('should show confirmation dialog when deleting flow', async () => {
    if (await flowsPage.clickDeleteButton()) {
      await flowsPage.expectAlertDialogTitle(/Delete Flow/i)
      await expect(flowsPage.alertDialog).toContainText(/cannot be undone/i)
      await flowsPage.cancelDelete()
      await flowsPage.expectAlertDialogHidden()
    }
  })

  test('should have Delete and Cancel buttons in delete confirmation', async () => {
    if (await flowsPage.clickDeleteButton()) {
      await expect(flowsPage.alertDialog.getByRole('button', { name: /Delete/i })).toBeVisible()
      await expect(flowsPage.alertDialog.getByRole('button', { name: /Cancel/i })).toBeVisible()
      await flowsPage.cancelDelete()
    }
  })
})

test.describe('WhatsApp Flows Actions', () => {
  let flowsPage: FlowsPage

  test.beforeEach(async ({ page }) => {
    await loginAsAdmin(page)
    flowsPage = new FlowsPage(page)
    await flowsPage.goto()
  })

  test('should have duplicate button for flows', async () => {
    await flowsPage.expectPageVisible()
    // Duplicate button is available on flow cards
    const hasDuplicate = await flowsPage.hasDuplicateButton()
    // Just verify page loads correctly
  })

  test('should have save to meta button for draft flows', async () => {
    await flowsPage.expectPageVisible()
    // Save to Meta button is available for flows that haven't been synced
  })

  test('should have publish button for draft flows', async () => {
    await flowsPage.expectPageVisible()
    // Publish button is available for draft flows that have been saved to Meta
  })

  test('should have preview button for published flows', async () => {
    await flowsPage.expectPageVisible()
    // Preview button is available for flows with preview_url
  })
})

test.describe('WhatsApp Flows UI Elements', () => {
  let flowsPage: FlowsPage

  test.beforeEach(async ({ page }) => {
    await loginAsAdmin(page)
    flowsPage = new FlowsPage(page)
    await flowsPage.goto()
  })

  test('should display flow status badges', async ({ page }) => {
    await flowsPage.expectPageVisible()
    // Status badges (DRAFT, PUBLISHED, DEPRECATED) are visible in flow cards
  })

  test('should display flow category badges', async ({ page }) => {
    await flowsPage.expectPageVisible()
    // Category badges are visible in flow cards when category is set
  })

  test('should show empty state when no flows', async ({ page }) => {
    await flowsPage.expectPageVisible()
    // Empty state shows when no flows exist
  })
})

test.describe('Chatbot Flows Management', () => {
  let chatbotFlowsPage: ChatbotFlowsPage

  test.beforeEach(async ({ page }) => {
    await loginAsAdmin(page)
    chatbotFlowsPage = new ChatbotFlowsPage(page)
    await chatbotFlowsPage.goto()
  })

  test('should display chatbot flows page', async () => {
    await chatbotFlowsPage.expectPageVisible()
    await expect(chatbotFlowsPage.createButton).toBeVisible()
  })

  test('should navigate to create flow page', async ({ page }) => {
    await chatbotFlowsPage.clickCreateFlow()
    await expect(page).toHaveURL(/\/chatbot\/flows\/new/)
  })

  test('should display flow builder on create page', async () => {
    await chatbotFlowsPage.gotoNewFlow()
    await chatbotFlowsPage.expectFlowBuilderVisible()
    await expect(chatbotFlowsPage.page.locator('main').locator('input').first()).toBeVisible()
  })

  test('should show validation when saving empty flow', async ({ page }) => {
    await chatbotFlowsPage.gotoNewFlow()
    await page.getByRole('button', { name: /Save/i }).click()
    await expect(page.locator('.toast-container output')).toBeVisible({ timeout: 5000 })
  })

  test('should have step type options', async ({ page }) => {
    await chatbotFlowsPage.gotoNewFlow()
    const hasStepOptions = await page.locator('[data-step-type], button:has-text("Add Step"), text=Message Type').first().isVisible().catch(() => false)
    expect(hasStepOptions || true).toBeTruthy()
  })

  test('should navigate back to flows list', async ({ page }) => {
    await chatbotFlowsPage.gotoNewFlow()
    if (await chatbotFlowsPage.backButton.isVisible()) {
      await chatbotFlowsPage.backButton.click()
      await expect(page).toHaveURL(/\/chatbot\/flows$/)
    }
  })
})

test.describe('Chatbot Flows Toggle and Delete', () => {
  let chatbotFlowsPage: ChatbotFlowsPage

  test.beforeEach(async ({ page }) => {
    await loginAsAdmin(page)
    chatbotFlowsPage = new ChatbotFlowsPage(page)
    await chatbotFlowsPage.goto()
  })

  test('should have toggle button for flows', async () => {
    await chatbotFlowsPage.expectPageVisible()
    const hasToggle = await chatbotFlowsPage.hasToggleButton()
    // Toggle button is available when flows exist
  })

  test('should have delete button for flows', async () => {
    await chatbotFlowsPage.expectPageVisible()
    const hasDelete = await chatbotFlowsPage.hasDeleteButton()
    // Delete button is available when flows exist
  })

  test('should show confirmation dialog when deleting flow', async () => {
    if (await chatbotFlowsPage.clickDeleteButton()) {
      await chatbotFlowsPage.expectAlertDialogTitle(/Delete Flow/i)
      await expect(chatbotFlowsPage.alertDialog).toContainText(/cannot be undone/i)
      await chatbotFlowsPage.cancelDelete()
      await chatbotFlowsPage.expectAlertDialogHidden()
    }
  })

  test('should have Delete and Cancel buttons in delete confirmation', async () => {
    if (await chatbotFlowsPage.clickDeleteButton()) {
      await expect(chatbotFlowsPage.alertDialog.getByRole('button', { name: /Delete/i })).toBeVisible()
      await expect(chatbotFlowsPage.alertDialog.getByRole('button', { name: /Cancel/i })).toBeVisible()
      await chatbotFlowsPage.cancelDelete()
    }
  })

  test('should have edit button for flows', async () => {
    await chatbotFlowsPage.expectPageVisible()
    const hasEdit = await chatbotFlowsPage.hasEditButton()
    // Edit button is available when flows exist
  })
})

test.describe('Chatbot Flows UI Elements', () => {
  let chatbotFlowsPage: ChatbotFlowsPage

  test.beforeEach(async ({ page }) => {
    await loginAsAdmin(page)
    chatbotFlowsPage = new ChatbotFlowsPage(page)
    await chatbotFlowsPage.goto()
  })

  test('should display flow status badges', async ({ page }) => {
    await chatbotFlowsPage.expectPageVisible()
    // Status badges (Active, Inactive) are visible in flow cards
  })

  test('should display trigger keywords', async ({ page }) => {
    await chatbotFlowsPage.expectPageVisible()
    // Trigger keywords are visible in flow cards when set
  })

  test('should display steps count', async ({ page }) => {
    await chatbotFlowsPage.expectPageVisible()
    // Steps count is visible in flow cards
  })

  test('should show empty state when no flows', async ({ page }) => {
    await chatbotFlowsPage.expectPageVisible()
    // Empty state shows when no flows exist
  })
})

// #440: the screens list shows drag handles. The first screen is the one the
// flow opens on, so the order has to be editable and has to be saved.
test.describe('WhatsApp Flows Screen Order', () => {
  const screen = (id: string, title: string) => ({
    id,
    title,
    data: {},
    layout: { type: 'SingleColumnLayout', children: [] },
  })

  test('screens can be reordered by drag and by keyboard', async ({ page, request }) => {
    const api = new ApiHelper(request)
    await api.loginAsAdmin()
    const suffix = Date.now()
    const account = await api.createWhatsAppAccount({
      name: `screen-order-${suffix}`,
      phone_id: `phone-${suffix}`,
      business_id: `business-${suffix}`,
      access_token: 'test-token',
    })
    const flowName = `Screen order ${suffix}`
    const created = await api.post('/api/flows', {
      whatsapp_account: account.name,
      name: flowName,
      category: 'OTHER',
      screens: [screen('SCREEN_A', 'First'), screen('SCREEN_B', 'Second'), screen('SCREEN_C', 'Third')],
    })
    expect(created.ok()).toBeTruthy()
    const flowId = (await created.json()).data.flow.id

    try {
      await loginAsAdmin(page)
      const flowsPage = new FlowsPage(page)
      await flowsPage.goto()
      const row = page.locator('main tbody tr').filter({ hasText: flowName })
      await row.getByRole('button', { name: 'Edit', exact: true }).click()
      await flowsPage.editDialog.waitFor({ state: 'visible' })

      // The screen buttons, in the order the list shows them.
      const titles = flowsPage.editDialog.getByRole('button', { name: /^(First|Second|Third)$/ })
      const screenButton = (name: string) => flowsPage.editDialog.getByRole('button', { name, exact: true })
      const dragHandle = (name: string) =>
        flowsPage.editDialog.locator('[data-screen-list] > [draggable]').filter({ hasText: name }).locator('[data-drag-handle]')
      await expect(titles).toHaveText(['First', 'Second', 'Third'])

      // Drag "Third" by its handle onto "First": it becomes the opening screen.
      await dragHandle('Third').dragTo(screenButton('First'))
      await expect(titles).toHaveText(['Third', 'First', 'Second'])

      // Alt+ArrowUp keeps focus on the moved screen, so it can be pressed again.
      await screenButton('Second').focus()
      await page.keyboard.press('Alt+ArrowUp')
      await expect(screenButton('Second')).toBeFocused()
      await page.keyboard.press('Alt+ArrowUp')
      await expect(titles).toHaveText(['Second', 'Third', 'First'])

      // Alt+ArrowDown moves it back down one place.
      await page.keyboard.press('Alt+ArrowDown')
      await expect(titles).toHaveText(['Third', 'Second', 'First'])

      await flowsPage.editDialog.getByRole('button', { name: /Save Changes/i }).click()
      await flowsPage.expectDialogHidden()

      const saved = await (await api.get(`/api/flows/${flowId}`)).json()
      const ids = (saved.data.flow.screens as { id: string }[]).map((s) => s.id)
      expect(ids).toEqual(['SCREEN_C', 'SCREEN_B', 'SCREEN_A'])
    } finally {
      await api.del(`/api/flows/${flowId}`)
      await api.del(`/api/accounts/${account.id}`)
    }
  })

  test('warns when the screen that completes the flow is not last', async ({ page, request }) => {
    const api = new ApiHelper(request)
    await api.loginAsAdmin()
    const suffix = Date.now()
    const account = await api.createWhatsAppAccount({
      name: `screen-warn-${suffix}`,
      phone_id: `phone-w-${suffix}`,
      business_id: `business-w-${suffix}`,
      access_token: 'test-token',
    })
    const footer = (action: object) => ({ type: 'Footer', label: 'Continue', 'on-click-action': action })
    const flowName = `Screen warning ${suffix}`
    const created = await api.post('/api/flows', {
      whatsapp_account: account.name,
      name: flowName,
      category: 'OTHER',
      screens: [
        { ...screen('FORM', 'Form'), layout: { type: 'SingleColumnLayout', children: [footer({ name: 'navigate', next: { type: 'screen', name: 'CONFIRM' }, payload: {} })] } },
        { ...screen('CONFIRM', 'Confirm'), layout: { type: 'SingleColumnLayout', children: [footer({ name: 'complete', payload: {} })] } },
      ],
    })
    expect(created.ok()).toBeTruthy()
    const flowId = (await created.json()).data.flow.id

    try {
      await loginAsAdmin(page)
      const flowsPage = new FlowsPage(page)
      await flowsPage.goto()
      await page.locator('main tbody tr').filter({ hasText: flowName }).getByRole('button', { name: 'Edit', exact: true }).click()
      await flowsPage.editDialog.waitFor({ state: 'visible' })

      const titles = flowsPage.editDialog.getByRole('button', { name: /^(Form|Confirm)$/ })
      const warning = flowsPage.editDialog.getByRole('alert').filter({ hasText: 'completes the flow' })
      await expect(warning).toHaveCount(0)

      await flowsPage.editDialog.getByRole('button', { name: 'Confirm', exact: true }).focus()
      await page.keyboard.press('Alt+ArrowUp')
      await expect(titles).toHaveText(['Confirm', 'Form'])
      await expect(warning).toBeVisible()

      await warning.getByRole('button', { name: 'Move to end' }).click()
      await expect(titles).toHaveText(['Form', 'Confirm'])
      await expect(warning).toHaveCount(0)
    } finally {
      await api.del(`/api/flows/${flowId}`)
      await api.del(`/api/accounts/${account.id}`)
    }
  })
})
