import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { api } from '@/services/api'
import { useOrganizationsStore } from '@/stores/organizations'

export interface UserSettings {
  email_notifications?: boolean
  new_message_alerts?: boolean
  campaign_updates?: boolean
  call_ringtone?: CallRingtone
}

export type CallRingtone = 'ring' | 'beep' | 'none'

export interface Permission {
  id: string
  resource: string
  action: string
  description?: string
}

export interface UserRole {
  id: string
  name: string
  description?: string
  is_system: boolean
  permissions?: Permission[]
}

export interface User {
  id: string
  email: string
  full_name: string
  role_id?: string
  role?: UserRole
  organization_id: string
  organization_name?: string
  settings?: UserSettings
  is_available?: boolean
  is_super_admin?: boolean
}

export interface AuthState {
  user: User | null
}

export const useAuthStore = defineStore('auth', () => {
  const user = ref<User | null>(null)
  const breakStartedAt = ref<string | null>(null)

  const isAuthenticated = computed(() => !!user.value)
  const userRole = computed(() => user.value?.role?.name || 'agent')
  const organizationId = computed(() => user.value?.organization_id || '')
  const userSettings = computed(() => user.value?.settings || {})
  const isAvailable = computed(() => user.value?.is_available ?? true)

  function setAuth(authData: { user: User }) {
    user.value = authData.user
    localStorage.setItem('user', JSON.stringify(authData.user))
  }

  function clearAuth() {
    user.value = null

    // Tear the WebSocket down on any auth clear (logout or invalid session).
    // Logout is a client-side nav, so the singleton wsService and its backoff
    // timer would otherwise survive and reconnect-loop against a 401 forever.
    // Lazily imported to avoid a static auth <-> websocket import cycle
    // (websocket.ts imports this store for message handling). The microtask
    // deferral is harmless: user.value is already null, so the reconnect gate
    // bails even if a backoff timer were to fire in the gap.
    void import('@/services/websocket').then(m => m.wsService.disconnect())

    // Clean up localStorage (including legacy token keys)
    localStorage.removeItem('user')
    localStorage.removeItem('auth_token')
    localStorage.removeItem('refresh_token')
    // Org override is per-session: leaving it behind makes the next user on this
    // browser send X-Organization-ID for an org they may not belong to.
    localStorage.removeItem('selected_organization_id')
    useOrganizationsStore().reset()
  }

  /**
   * Restore session from localStorage (synchronous, no API calls).
   * Returns true if a valid user object was found in localStorage.
   * Does NOT verify the session with the server — the API interceptor
   * handles 401s and token refresh automatically.
   */
  function restoreSession(): boolean {
    const storedUser = localStorage.getItem('user')

    // Remove legacy token keys if present
    if (localStorage.getItem('auth_token')) {
      localStorage.removeItem('auth_token')
    }
    if (localStorage.getItem('refresh_token')) {
      localStorage.removeItem('refresh_token')
    }

    if (storedUser) {
      try {
        const parsed = JSON.parse(storedUser)
        if (!parsed || typeof parsed !== 'object' || !parsed.id || !parsed.email) {
          clearAuth()
          return false
        }
        user.value = parsed
        return true
      } catch {
        clearAuth()
        return false
      }
    }
    return false
  }

  // Fetch fresh user data from API (including updated permissions)
  async function refreshUserData(): Promise<boolean> {
    try {
      const response = await api.get('/me')
      const freshUser = response.data.data
      user.value = freshUser
      localStorage.setItem('user', JSON.stringify(freshUser))
      return true
    } catch {
      // If unauthorized, clear auth
      return false
    }
  }

  async function login(email: string, password: string): Promise<void> {
    const response = await api.post('/auth/login', { email, password })
    // Server sets cookies; response body has { user, expires_in }
    setAuth({ user: response.data.data.user })
  }

  async function register(data: {
    email: string
    password: string
    full_name: string
    organization_id: string
  }): Promise<void> {
    const response = await api.post('/auth/register', data)
    setAuth({ user: response.data.data.user })
  }

  async function switchOrg(organizationId: string): Promise<void> {
    const response = await api.post('/auth/switch-org', { organization_id: organizationId })
    setAuth({ user: response.data.data.user })
    // Update localStorage org override
    localStorage.setItem('selected_organization_id', organizationId)
  }

  async function logout(): Promise<void> {
    try {
      await api.post('/auth/logout', {})
    } catch {
      // Ignore logout errors
    } finally {
      clearAuth()
    }
  }

  function setAvailability(available: boolean, breakStart?: string | null) {
    if (user.value) {
      user.value = { ...user.value, is_available: available }
      localStorage.setItem('user', JSON.stringify(user.value))
    }
    // Track break start time
    if (!available && breakStart) {
      breakStartedAt.value = breakStart
      localStorage.setItem('break_started_at', breakStart)
    } else if (available) {
      breakStartedAt.value = null
      localStorage.removeItem('break_started_at')
    }
  }

  function restoreBreakTime() {
    const stored = localStorage.getItem('break_started_at')
    if (stored && !isAvailable.value) {
      breakStartedAt.value = stored
    }
  }

  // Check if user has a specific permission
  function hasPermission(resource: string, action: string = 'read'): boolean {
    // Super admins have all permissions
    if (user.value?.is_super_admin) {
      return true
    }

    const permissions = user.value?.role?.permissions
    if (!permissions || permissions.length === 0) {
      return false
    }

    return permissions.some(p => p.resource === resource && p.action === action)
  }

  return {
    user,
    breakStartedAt,
    isAuthenticated,
    userRole,
    organizationId,
    userSettings,
    isAvailable,
    setAuth,
    clearAuth,
    restoreSession,
    restoreBreakTime,
    refreshUserData,
    login,
    register,
    switchOrg,
    logout,
    setAvailability,
    hasPermission
  }
})
