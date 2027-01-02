import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { organizationsService, usersService, type Organization } from '@/services/api'

const SELECTED_ORG_KEY = 'selected_organization_id'

export const useOrganizationsStore = defineStore('organizations', () => {
  const organizations = ref<Organization[]>([])
  const myOrganizations = ref<Array<{
    organization_id: string
    name: string
    slug: string
    role_name: string
    is_default: boolean
    logo?: string
  }>>([])
  // Memberships in total, and matching the search behind the loaded list.
  const myOrgTotal = ref(0)
  const myOrgMatches = ref(0)
  const myOrgsLoading = ref(false)
  const myOrgsFailed = ref(false)
  const currentOrg = ref<Organization | null>(null)
  let loadedSearch = ''
  let loadedPage = 1
  let firstPage: typeof myOrganizations.value = []
  let myOrgsRequest = 0
  let currentOrgRequest = 0
  const selectedOrgId = ref<string | null>(null)
  const loading = ref(false)
  const error = ref<string | null>(null)

  const selectedOrganization = computed(() => {
    if (!selectedOrgId.value) return null
    return organizations.value.find(org => org.id === selectedOrgId.value) || null
  })

  const isMultiOrg = computed(() => myOrgTotal.value > 1)
  const hasMoreMyOrganizations = computed(() => myOrganizations.value.length < myOrgMatches.value)

  // Initialize from localStorage
  function init() {
    const stored = localStorage.getItem(SELECTED_ORG_KEY)
    if (stored) {
      selectedOrgId.value = stored
    }
  }

  async function fetchOrganizations(): Promise<void> {
    loading.value = true
    error.value = null
    try {
      const response = await organizationsService.list()
      organizations.value = (response.data as any).data?.organizations || response.data?.organizations || []
    } catch (err: any) {
      error.value = err.response?.data?.message || 'Failed to fetch organizations'
      organizations.value = []
    } finally {
      loading.value = false
    }
  }

  async function fetchMyOrganizations({ search = '', page = 1 } = {}): Promise<void> {
    const request = ++myOrgsRequest
    myOrgsLoading.value = true
    myOrgsFailed.value = false
    // Leaving a search shows the unfiltered list at once, even if the request then fails.
    if (!search && loadedSearch) {
      myOrganizations.value = firstPage
      myOrgMatches.value = myOrgTotal.value
      loadedSearch = ''
      loadedPage = 1
    }
    try {
      const response = await usersService.listMyOrganizations({ search: search || undefined, page })
      if (request !== myOrgsRequest) return
      const data = (response.data as any).data
      const items = data?.organizations || []
      myOrganizations.value = page > 1 ? [...myOrganizations.value, ...items] : items
      myOrgMatches.value = data?.total ?? 0
      loadedSearch = search
      loadedPage = page
      if (!search) {
        myOrgTotal.value = myOrgMatches.value
        if (page === 1) firstPage = items
      }
    } catch {
      if (request === myOrgsRequest) myOrgsFailed.value = true
    } finally {
      if (request === myOrgsRequest) myOrgsLoading.value = false
    }
  }

  function loadMoreMyOrganizations(): Promise<void> {
    return fetchMyOrganizations({ search: loadedSearch, page: loadedPage + 1 })
  }

  async function fetchCurrentOrganization(): Promise<void> {
    const request = ++currentOrgRequest
    try {
      const response = await organizationsService.current()
      if (request === currentOrgRequest) currentOrg.value = (response.data as any).data ?? null
    } catch {
      // Keep the last known one.
    }
  }

  /** Re-fetches the lists the sidebar shows (after a name or logo change). */
  async function refresh(isSuperAdmin: boolean): Promise<void> {
    await Promise.all([fetchMyOrganizations(), isSuperAdmin ? fetchOrganizations() : fetchCurrentOrganization()])
  }

  /** Drops the signed-in user's orgs, including responses still in flight. */
  function reset() {
    myOrgsRequest++
    currentOrgRequest++
    myOrganizations.value = []
    firstPage = []
    myOrgTotal.value = 0
    myOrgMatches.value = 0
    myOrgsLoading.value = false
    myOrgsFailed.value = false
    currentOrg.value = null
    loadedSearch = ''
    loadedPage = 1
  }

  function selectOrganization(orgId: string | null) {
    selectedOrgId.value = orgId
    if (orgId) {
      localStorage.setItem(SELECTED_ORG_KEY, orgId)
    } else {
      localStorage.removeItem(SELECTED_ORG_KEY)
    }
  }

  async function addMember(data: { email: string; role_id?: string }): Promise<void> {
    try {
      await organizationsService.addMember(data)
    } catch (err: any) {
      error.value = err.response?.data?.message || 'Failed to add member'
      throw err
    }
  }

  return {
    organizations,
    myOrganizations,
    myOrgTotal,
    myOrgsLoading,
    myOrgsFailed,
    hasMoreMyOrganizations,
    currentOrg,
    isMultiOrg,
    selectedOrgId,
    selectedOrganization,
    loading,
    error,
    init,
    fetchOrganizations,
    fetchMyOrganizations,
    loadMoreMyOrganizations,
    fetchCurrentOrganization,
    refresh,
    reset,
    selectOrganization,
    addMember
  }
})
