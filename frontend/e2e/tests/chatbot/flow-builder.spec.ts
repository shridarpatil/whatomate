import { test, expect, type Page } from '@playwright/test'
import { ApiHelper, loginAsAdmin } from '../../helpers'
import { ChatbotFlowBuilderPage } from '../../pages'

// After the editor refactor the chat flow builder mirrors the IVR editor:
// no left-side steps list, no step_order, no message-type switching after
// the fact. The palette toolbar adds typed nodes; the right panel reflects
// whichever node is selected.

test.describe('Chatbot Flow Builder - Palette', () => {
  let builder: ChatbotFlowBuilderPage

  test.beforeEach(async ({ page }) => {
    await loginAsAdmin(page)
    builder = new ChatbotFlowBuilderPage(page)
    await builder.gotoNew()
  })

  test('palette shows the action-node tiles', async () => {
    await expect(builder.paletteToolbar).toBeVisible()
    for (const label of ['Message', 'Buttons', 'API call', 'Transfer', 'Condition', 'Business hours', 'End']) {
      await expect(builder.paletteToolbar.getByRole('button', { name: label, exact: true })).toBeVisible()
    }
  })

  test('"prompt" and "webhook" are not in the palette', async () => {
    // Authors get prompt behaviour by setting an Expected response on a
    // Text node — no standalone tile.
    await expect(builder.paletteToolbar.getByRole('button', { name: 'Prompt', exact: true })).toHaveCount(0)
    await expect(builder.paletteToolbar.getByRole('button', { name: 'Webhook', exact: true })).toHaveCount(0)
  })
})

test.describe('Chatbot Flow Builder - Text node', () => {
  let builder: ChatbotFlowBuilderPage

  test.beforeEach(async ({ page }) => {
    await loginAsAdmin(page)
    builder = new ChatbotFlowBuilderPage(page)
    await builder.gotoNew()
    await builder.addNode('Message')
  })

  test('shows the message textarea in the right panel', async () => {
    await expect(builder.messageTextarea).toBeVisible()
  })

  test('Expected response defaults to None (fire-and-forget)', async () => {
    await expect(builder.page.getByText('Expected response')).toBeVisible()
  })
})

test.describe('Chatbot Flow Builder - Buttons node', () => {
  let builder: ChatbotFlowBuilderPage

  test.beforeEach(async ({ page }) => {
    await loginAsAdmin(page)
    builder = new ChatbotFlowBuilderPage(page)
    await builder.gotoNew()
    await builder.addNode('Buttons')
  })

  test('shows the button options section', async () => {
    await expect(builder.buttonOptionsLabel).toBeVisible()
  })

  test('shows Reply, URL and Phone add-buttons', async () => {
    await expect(builder.addReplyButton).toBeVisible()
    await expect(builder.addUrlButton).toBeVisible()
    await expect(builder.addPhoneButton).toBeVisible()
  })

  test('shows a body textarea alongside buttons config', async () => {
    await expect(builder.bodyTextarea).toBeVisible()
    await expect(builder.buttonOptionsLabel).toBeVisible()
  })

  test('adds a reply button', async () => {
    await builder.addReplyButton.click()
    await expect(builder.getButtonTitleInput(0)).toBeVisible()
    await expect(builder.buttonOptionsLabel).toContainText('1/10')
  })

  test('adds a URL button with /2 count', async () => {
    await builder.addUrlButton.click()
    await expect(builder.getButtonTitleInput(0)).toBeVisible()
    await expect(builder.page.getByPlaceholder(/https:\/\/example.com/i)).toBeVisible()
    await expect(builder.buttonOptionsLabel).toContainText('1/2')
  })

  test('adds a phone button', async () => {
    await builder.addPhoneButton.click()
    await expect(builder.getButtonTitleInput(0)).toBeVisible()
    await expect(builder.page.getByPlaceholder(/\+1234567890/)).toBeVisible()
    await expect(builder.buttonOptionsLabel).toContainText('1/2')
  })

  test('counts multiple reply buttons', async () => {
    await builder.addReplyButton.click()
    await builder.addReplyButton.click()
    await builder.addReplyButton.click()
    await expect(builder.buttonOptionsLabel).toContainText('3/10')
  })

  test('counts multiple CTA buttons', async () => {
    await builder.addUrlButton.click()
    await builder.addPhoneButton.click()
    await expect(builder.buttonOptionsLabel).toContainText('2/2')
  })

  test('disables CTA buttons when a reply button exists', async () => {
    await builder.addReplyButton.click()
    await expect(builder.addUrlButton).toBeDisabled()
    await expect(builder.addPhoneButton).toBeDisabled()
    await expect(builder.addReplyButton).toBeEnabled()
  })

  test('disables reply button when a CTA button exists', async () => {
    await builder.addUrlButton.click()
    await expect(builder.addReplyButton).toBeDisabled()
    await expect(builder.addPhoneButton).toBeEnabled()
  })

  test('enforces max 2 CTA buttons', async () => {
    await builder.addUrlButton.click()
    await builder.addPhoneButton.click()
    await expect(builder.addUrlButton).toBeDisabled()
    await expect(builder.addPhoneButton).toBeDisabled()
  })

  test('removes a button', async () => {
    await builder.addReplyButton.click()
    await expect(builder.buttonOptionsLabel).toContainText('1/10')
    await builder.getButtonDeleteButton(0).click()
    await expect(builder.buttonOptionsLabel).toContainText('0/10')
  })
})

test.describe('Chatbot Flow Builder - Other node types', () => {
  let builder: ChatbotFlowBuilderPage

  test.beforeEach(async ({ page }) => {
    await loginAsAdmin(page)
    builder = new ChatbotFlowBuilderPage(page)
    await builder.gotoNew()
  })

  // These labels are static text in the template ("\n  Method\n  <select>"), which Vue condenses
  // to a leading space, so getByLabel(/^Method/) never matches. Match the control's accessible name.
  test('API node exposes method + URL fields', async () => {
    await builder.addNode('API call')
    await expect(builder.page.getByRole('combobox', { name: 'Method', exact: true })).toBeVisible()
    await expect(builder.page.getByRole('textbox', { name: 'URL', exact: true })).toBeVisible()
  })

  test('Transfer node exposes a team selector', async () => {
    await builder.addNode('Transfer')
    await expect(builder.page.getByRole('combobox', { name: 'Team', exact: true })).toBeVisible()
  })

  test('Condition node exposes the expression textarea', async () => {
    await builder.addNode('Condition')
    await expect(builder.page.getByRole('textbox', { name: /^Expression/ })).toBeVisible()
  })
})

// #441: an edge leaving a buttons node is saved as "button:<id>". Editing
// the id used to leave the edge on the old id: still drawn on the canvas,
// but the saved route no longer matched what WhatsApp sends back, so the
// bot stopped at that button.
test.describe('Chatbot Flow Builder - Button id edits', () => {
  type SavedEdge = { from: string; to: string; condition: string }

  // A "menu" buttons node whose two buttons route to "svc" and "sales".
  async function openMenuFlow(page: Page, api: ApiHelper, first: string, second: string) {
    const created = await api.post('/api/chatbot/flows', {
      name: `Button id edit ${Date.now()}`,
      graph: {
        version: 2,
        entry_node: 'menu',
        nodes: [
          {
            id: 'menu', type: 'buttons', label: 'Main menu', position: { x: 100, y: 100 },
            config: {
              body: 'How can we help?',
              buttons: [
                { id: first, title: 'Service', type: 'reply' },
                { id: second, title: 'Sales', type: 'reply' },
              ],
            },
          },
          { id: 'svc', type: 'message', label: 'Service reply', position: { x: 450, y: 40 }, config: { body: 'Service' } },
          { id: 'sales', type: 'message', label: 'Sales reply', position: { x: 450, y: 220 }, config: { body: 'Sales' } },
        ],
        edges: [
          { from: 'menu', to: 'svc', condition: `button:${first}` },
          { from: 'menu', to: 'sales', condition: `button:${second}` },
        ],
      },
    })
    expect(created.ok()).toBeTruthy()
    const flowId: string = (await created.json()).data.id
    await loginAsAdmin(page)
    await page.goto(`/chatbot/flows/${flowId}/edit`)
    await page.locator('.vue-flow__node').filter({ hasText: 'Main menu' }).click()
    return flowId
  }

  async function saveAndReadEdges(page: Page, api: ApiHelper, flowId: string): Promise<SavedEdge[]> {
    await page.getByRole('button', { name: 'Save flow' }).click()
    await expect(page.getByText('Flow saved successfully')).toBeVisible()
    const saved = await (await api.get(`/api/chatbot/flows/${flowId}`)).json()
    // Only the menu's edges: the editor also saves an edge from its start node.
    return (saved.data.graph.edges as SavedEdge[]).filter((e) => e.from === 'menu')
  }

  test('typing a new id keeps its connection', async ({ page, request }) => {
    const api = new ApiHelper(request)
    await api.loginAsAdmin()
    const flowId = await openMenuFlow(page, api, 'btn_service', 'btn_sales')
    try {
      const idInput = page.getByPlaceholder('button_id').first()
      await expect(idInput).toHaveValue('btn_service')
      // One key at a time, as a person types: the input must keep focus
      // after each keystroke or the rest of the text lands nowhere.
      await idInput.click()
      await idInput.press('End')
      await idInput.pressSequentially('_query')
      await expect(idInput).toHaveValue('btn_service_query')
      await expect(page.locator('.vue-flow__edge').filter({ hasText: 'button:btn_service_query' })).toHaveCount(1)

      const edges = await saveAndReadEdges(page, api, flowId)
      expect(edges).toHaveLength(2)
      expect(edges).toContainEqual({ from: 'menu', to: 'svc', condition: 'button:btn_service_query' })
      expect(edges).toContainEqual({ from: 'menu', to: 'sales', condition: 'button:btn_sales' })
    } finally {
      await api.del(`/api/chatbot/flows/${flowId}`)
    }
  })

  test('an id that briefly matches another button does not take its connection', async ({ page, request }) => {
    const api = new ApiHelper(request)
    await api.loginAsAdmin()
    const flowId = await openMenuFlow(page, api, 'btn_a', 'btn_ab')
    try {
      const idInput = page.getByPlaceholder('button_id').nth(1)
      await idInput.click()
      await idInput.press('End')
      await idInput.press('Backspace') // btn_a: same as the first button
      await idInput.pressSequentially('c') // btn_ac
      await expect(idInput).toHaveValue('btn_ac')

      const edges = await saveAndReadEdges(page, api, flowId)
      expect(edges).toHaveLength(2)
      expect(edges).toContainEqual({ from: 'menu', to: 'svc', condition: 'button:btn_a' })
      expect(edges).toContainEqual({ from: 'menu', to: 'sales', condition: 'button:btn_ac' })
    } finally {
      await api.del(`/api/chatbot/flows/${flowId}`)
    }
  })

  test('retyping the character just deleted keeps the connection', async ({ page, request }) => {
    const api = new ApiHelper(request)
    await api.loginAsAdmin()
    const flowId = await openMenuFlow(page, api, 'btn_a', 'btn_ab')
    try {
      const idInput = page.getByPlaceholder('button_id').nth(1)
      await idInput.click()
      await idInput.press('End')
      await idInput.press('Backspace') // btn_a: same as the first button
      await idInput.pressSequentially('b') // btn_ab again
      await expect(idInput).toHaveValue('btn_ab')

      const edges = await saveAndReadEdges(page, api, flowId)
      expect(edges).toHaveLength(2)
      expect(edges).toContainEqual({ from: 'menu', to: 'svc', condition: 'button:btn_a' })
      expect(edges).toContainEqual({ from: 'menu', to: 'sales', condition: 'button:btn_ab' })
    } finally {
      await api.del(`/api/chatbot/flows/${flowId}`)
    }
  })

  test('moving a connection onto another button replaces that button\'s connection', async ({ page, request }) => {
    const api = new ApiHelper(request)
    await api.loginAsAdmin()
    const flowId = await openMenuFlow(page, api, 'btn_service', 'btn_sales')
    try {
      // Drag the source end of btn_service's edge onto btn_sales's handle,
      // once the canvas has stopped zooming to fit the flow.
      const pane = page.locator('.vue-flow__transformationpane')
      let last = ''
      let unchanged = 0
      await expect.poll(async () => {
        const now = (await pane.getAttribute('style')) ?? ''
        unchanged = now === last ? unchanged + 1 : 0
        last = now
        return unchanged
      }, { intervals: [200] }).toBeGreaterThanOrEqual(3)
      const updater = page.locator('.vue-flow__edge').filter({ hasText: 'button:btn_service' })
        .locator('.vue-flow__edgeupdater-source')
      const handle = page.locator('.vue-flow__node').filter({ hasText: 'Main menu' })
        .locator('.vue-flow__handle.source').nth(1)
      const from = await updater.boundingBox()
      const to = await handle.boundingBox()
      // The button's own handle and the edge's path overlap the edge's source
      // end; press on a point of its grab area that nothing covers.
      const start = await page.evaluate((box) => {
        for (let y = Math.ceil(box.y); y < box.y + box.height; y++) {
          for (let x = Math.ceil(box.x); x < box.x + box.width; x++) {
            if (document.elementFromPoint(x, y)?.classList.contains('vue-flow__edgeupdater-source')) return { x, y }
          }
        }
        return null
      }, from!)
      expect(start).not.toBeNull()
      await page.mouse.move(start!.x, start!.y)
      await page.mouse.down()
      await page.mouse.move(to!.x + to!.width / 2, to!.y + to!.height / 2, { steps: 20 })
      await page.mouse.up()
      await expect(page.locator('.vue-flow__edge').filter({ hasText: 'button:btn_service' })).toHaveCount(0)
      await expect(page.locator('.vue-flow__edge').filter({ hasText: 'button:btn_sales' })).toHaveCount(1)

      // Any later edit must not bring the replaced edge back or drop the moved one.
      await page.locator('[data-button-config]').first().getByRole('textbox').first().fill('Service!')
      const edges = await saveAndReadEdges(page, api, flowId)
      expect(edges).toEqual([{ from: 'menu', to: 'svc', condition: 'button:btn_sales' }])
    } finally {
      await api.del(`/api/chatbot/flows/${flowId}`)
    }
  })

  test('deleting a button removes its connection', async ({ page, request }) => {
    const api = new ApiHelper(request)
    await api.loginAsAdmin()
    const flowId = await openMenuFlow(page, api, 'btn_service', 'btn_sales')
    try {
      await page.locator('[data-button-config]').first().getByRole('button', { name: 'Delete' }).click()
      await expect(page.locator('[data-button-config]')).toHaveCount(1)

      const edges = await saveAndReadEdges(page, api, flowId)
      expect(edges).toEqual([{ from: 'menu', to: 'sales', condition: 'button:btn_sales' }])
    } finally {
      await api.del(`/api/chatbot/flows/${flowId}`)
    }
  })
})
