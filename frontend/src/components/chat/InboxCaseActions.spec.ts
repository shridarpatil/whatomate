// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive, type App } from 'vue'
import InboxCaseActions from './InboxCaseActions.vue'
import type { InboxCase } from '@/services/inbox'

const service = vi.hoisted(() => ({ conversation: vi.fn(), update: vi.fn() }))
vi.mock('@/services/inbox', () => ({ inboxService: service }))
vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key, locale: { value: 'en' } }),
}))
vi.mock('@/lib/toast', () => ({ toast: { error: vi.fn() } }))

const envelope = (value: InboxCase | null) => ({
  data: { data: { case: value, activity: [] } },
})
const caseFor = (
  id: string,
  status: InboxCase['status'] = 'open',
): InboxCase => ({
  id,
  contact_id: id,
  account_id: 'account',
  status,
  priority: 'normal',
  version: 1,
})
function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((done) => {
    resolve = done
  })
  return { promise, resolve }
}
const settle = async () => {
  await new Promise((resolve) => setTimeout(resolve, 0))
  await nextTick()
}

describe('case controls preserve the current conversation', () => {
  let app: App
  let container: HTMLElement
  let context: { accountId: string; contactId: string; canWrite: boolean }
  const changed = vi.fn()
  beforeEach(() => {
    vi.resetAllMocks()
    context = reactive({ accountId: 'account', contactId: 'a', canWrite: true })
    container = document.createElement('div')
    document.body.append(container)
  })
  afterEach(() => {
    app?.unmount()
    container.remove()
  })
  const mount = () => {
    app = createApp({
      render: () => h(InboxCaseActions, { ...context, onChanged: changed }),
    })
    app.mount(container)
  }
  const status = () =>
    container.querySelector<HTMLSelectElement>(
      'select[aria-label="inboxWorkflow.caseStatus"]',
    )

  it('shows a recoverable failure and retries without hiding the section', async () => {
    service.conversation
      .mockRejectedValueOnce(new Error('synthetic unavailable'))
      .mockResolvedValueOnce(envelope(null))
    mount()
    await settle()
    expect(container.querySelector('[role="alert"]')?.textContent).toContain(
      'inboxWorkflow.loadError',
    )
    container.querySelector<HTMLButtonElement>('[role="alert"] button')!.click()
    await settle()
    expect(container.querySelector('[role="alert"]')).toBeNull()
    expect(container.textContent).toContain('inboxWorkflow.startCase')
    expect(service.conversation).toHaveBeenCalledTimes(2)
  })

  it('discards an earlier response after the selected contact changes', async () => {
    const earlier = deferred<ReturnType<typeof envelope>>()
    service.conversation
      .mockReturnValueOnce(earlier.promise)
      .mockResolvedValueOnce(envelope(caseFor('b', 'pending')))
    mount()
    context.contactId = 'b'
    await settle()
    expect(status()?.value).toBe('pending')
    earlier.resolve(envelope(caseFor('a', 'resolved')))
    await settle()
    expect(status()?.value).toBe('pending')
  })

  it('discards an old mutation result without disabling the next conversation', async () => {
    const mutation = deferred<ReturnType<typeof envelope>>()
    service.conversation
      .mockResolvedValueOnce(envelope(caseFor('a')))
      .mockResolvedValueOnce(envelope(caseFor('b', 'pending')))
    service.update.mockReturnValueOnce(mutation.promise)
    mount()
    await settle()
    Array.from(container.querySelectorAll('button'))
      .find((button) => button.textContent?.includes('inboxUX.resolveAction'))!
      .click()
    context.contactId = 'b'
    await settle()
    mutation.resolve(envelope(caseFor('a', 'resolved')))
    await settle()
    expect(status()?.value).toBe('pending')
    expect(status()?.disabled).toBe(false)
    expect(changed).not.toHaveBeenCalled()
  })
})
