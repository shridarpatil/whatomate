import { describe, it, expect, vi, beforeEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import { useOrganizationsStore } from './organizations'
import { useAuthStore } from './auth'

const listMine = vi.fn()
const current = vi.fn()

vi.mock('@/services/api', () => ({
  api: {},
  usersService: { listMyOrganizations: (...args: unknown[]) => listMine(...args) },
  organizationsService: { current: () => current() },
}))
vi.mock('@/services/websocket', () => ({ wsService: { disconnect: vi.fn() } }))

const org = (id: string) => ({ organization_id: id, name: id, slug: id, role_name: 'admin', is_default: false })

const page = (ids: string[], total: number) => ({
  data: { data: { organizations: ids.map(org), total, page: 1, limit: 50 } },
})

beforeEach(() => {
  setActivePinia(createPinia())
  listMine.mockReset()
  current.mockReset()
  vi.stubGlobal('localStorage', { removeItem: vi.fn() })
})

describe('organizations store', () => {
  it('counts memberships by total, not by the loaded page', async () => {
    listMine.mockResolvedValue(page(['a'], 3))
    const store = useOrganizationsStore()

    await store.fetchMyOrganizations()

    expect(store.isMultiOrg).toBe(true)
    expect(store.myOrgTotal).toBe(3)
  })

  it('keeps the total when a search narrows the list', async () => {
    listMine.mockResolvedValueOnce(page(['a', 'b', 'c'], 3)).mockResolvedValueOnce(page(['b'], 1))
    const store = useOrganizationsStore()

    await store.fetchMyOrganizations()
    await store.fetchMyOrganizations({ search: 'b' })

    expect(store.isMultiOrg).toBe(true)
    expect(store.myOrgTotal).toBe(3)
    expect(listMine).toHaveBeenLastCalledWith(expect.objectContaining({ search: 'b' }))
  })

  it('ignores an older search that resolves late', async () => {
    let resolveOlder!: (value: unknown) => void
    listMine
      .mockReturnValueOnce(new Promise((resolve) => { resolveOlder = resolve }))
      .mockResolvedValueOnce(page(['newer'], 1))
    const store = useOrganizationsStore()

    const older = store.fetchMyOrganizations({ search: 'n' })
    await store.fetchMyOrganizations({ search: 'ne' })
    resolveOlder(page(['older'], 1))
    await older

    expect(store.myOrganizations.map((o) => o.organization_id)).toEqual(['newer'])
  })

  it('has the active organization when it is not on the loaded page', async () => {
    listMine.mockResolvedValue(page(['a'], 60))
    current.mockResolvedValue({ data: { data: { id: 'z', name: 'Zed', logo: 'data:image/png;base64,eg==' } } })
    const store = useOrganizationsStore()

    await store.refresh(false)

    expect(store.currentOrg).toMatchObject({ id: 'z', name: 'Zed', logo: 'data:image/png;base64,eg==' })
  })

  it('drops the previous user orgs on logout, even if the next fetch fails', async () => {
    listMine.mockResolvedValueOnce(page(['a', 'b'], 2)).mockRejectedValueOnce(new Error('offline'))
    current.mockResolvedValue({ data: { data: { id: 'a', name: 'a' } } })
    const store = useOrganizationsStore()
    await store.refresh(false)

    useAuthStore().clearAuth()
    await store.fetchMyOrganizations()

    expect(store.myOrganizations).toEqual([])
    expect(store.myOrgTotal).toBe(0)
    expect(store.currentOrg).toBeNull()
  })

  it('ignores responses still in flight at logout', async () => {
    let resolveList!: (value: unknown) => void
    let resolveCurrent!: (value: unknown) => void
    listMine.mockReturnValue(new Promise((resolve) => { resolveList = resolve }))
    current.mockReturnValue(new Promise((resolve) => { resolveCurrent = resolve }))
    const store = useOrganizationsStore()
    const pending = store.refresh(false)

    useAuthStore().clearAuth()
    resolveList(page(['a'], 1))
    resolveCurrent({ data: { data: { id: 'a', name: 'a' } } })
    await pending

    expect(store.myOrganizations).toEqual([])
    expect(store.myOrgTotal).toBe(0)
    expect(store.currentOrg).toBeNull()
    expect(store.myOrgsLoading).toBe(false)
  })
})
