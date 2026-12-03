<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import { MessageSquare, Menu } from '@/lib/icons'
import { wsService } from '@/services/websocket'
import { authService } from '@/services/api'
import OrganizationSwitcher from './OrganizationSwitcher.vue'
import UserMenu from './UserMenu.vue'
import SettingsNav from './SettingsNav.vue'
import ActiveCallPanel from '@/components/calling/ActiveCallPanel.vue'
import { ScrollToTop } from '@/components/shared'
import { navigationSections, type NavSection } from './navigation'

const { t } = useI18n()

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const layout = ref<HTMLElement | null>(null)

// Refresh user data and connect WebSocket on mount
onMounted(() => {
  if (authStore.isAuthenticated) {
    // Fetch fresh permissions in background (non-destructive — interceptor handles 401)
    authStore.refreshUserData()

    wsService.connect(async () => {
      try {
        const resp = await authService.getWSToken()
        return resp.data.data.token
      } catch {
        return null
      }
    })
  }
})

function filterItems(items: NavSection['items']) {
  return items
    .filter(item => {
      if (item.childPermissions) {
        return item.childPermissions.some(p => authStore.hasPermission(p, 'read'))
      }
      return !item.permission || authStore.hasPermission(item.permission, 'read')
    })
    .map(item => {
      const filteredChildren = item.children?.filter(
        child => !child.permission || authStore.hasPermission(child.permission, 'read')
      )

      let effectivePath = item.path
      if (item.childPermissions && item.permission && !authStore.hasPermission(item.permission, 'read') && filteredChildren?.length) {
        effectivePath = filteredChildren[0].path
      }

      const originalPath = item.path
      const isActive = originalPath === '/'
        ? route.name === 'dashboard'
        : originalPath === '/chat'
          ? route.name === 'chat' || route.name === 'chat-conversation'
          : route.path.startsWith(originalPath)

      return {
        ...item,
        path: effectivePath,
        active: isActive,
        children: filteredChildren
      }
    })
}

// Filter navigation sections based on user permissions
const navSections = computed(() => {
  return navigationSections
    .map(section => ({
      ...section,
      items: filterItems(section.items)
    }))
    .filter(section => section.items.length > 0)
})

// Settings pages carry their own grouped menu (SettingsNav) instead of a sidebar sub-list.
const isSettings = computed(() => route.path === '/settings' || route.path.startsWith('/settings/'))

const mainSections = computed(() => navSections.value.filter(s => !s.pinBottom))
const bottomSections = computed(() => navSections.value.filter(s => s.pinBottom))

// On phones the sidebar is an overlay: data-sidebar-open means it is shown. Close it after navigating.
const sidebarOpen = ref(false)
let observer: MutationObserver | null = null
onMounted(() => {
  if (layout.value) {
    sidebarOpen.value = layout.value.hasAttribute('data-sidebar-open')
    observer = new MutationObserver(() => {
      sidebarOpen.value = layout.value?.hasAttribute('data-sidebar-open') ?? false
    })
    observer.observe(layout.value, { attributes: true, attributeFilter: ['data-sidebar-open'] })
  }
})
onUnmounted(() => observer?.disconnect())

const closeMobileSidebar = () => {
  if (window.matchMedia('(max-width: 768px)').matches) {
    layout.value?.removeAttribute('data-sidebar-open')
  }
}

const handleLogout = async () => {
  await authStore.logout()
  router.push('/login')
}
</script>

<template>
  <div ref="layout" data-sidebar-layout>
    <!-- Skip link for accessibility -->
    <a href="#main-content" class="skip-link">{{ $t('nav.skipToMain') }}</a>


    <!-- Mobile header -->
    <header class="fixed top-0 left-0 right-0 z-50 flex h-12 items-center justify-between border-b border-white/[0.08] light:border-gray-200 bg-[#0a0a0b]/95 light:bg-white/95 backdrop-blur-sm px-3 md:hidden">
      <RouterLink to="/" class="flex items-center gap-2">
        <div class="h-7 w-7 rounded-lg bg-gradient-to-br from-emerald-500 to-green-600 flex items-center justify-center shadow-lg shadow-emerald-500/20">
          <MessageSquare class="h-4 w-4 text-white" />
        </div>
        <span class="font-semibold text-sm text-white light:text-gray-900">Sampark Saathi</span>
    <!-- Phones only: slim top bar with the menu toggle -->
    <header data-sidebar-header>
      <button type="button" data-sidebar-toggle :aria-label="t('nav.toggleMenu')" :aria-expanded="sidebarOpen">
        <Menu :size="16" aria-hidden="true" />
      </button>
      <RouterLink to="/" class="hstack gap-2">
        <MessageSquare :size="16" aria-hidden="true" />
        <strong>Whatomate</strong>
      </RouterLink>
    </header>

    <!-- Mobile menu overlay -->
    <div
      v-if="isMobileMenuOpen"
      class="fixed inset-0 z-40 bg-black/60 light:bg-black/30 backdrop-blur-sm md:hidden"
      @click="isMobileMenuOpen = false"
    />

    <!-- Sidebar -->
    <aside
      :class="[
        'flex flex-col border-r border-white/[0.08] light:border-gray-200 bg-[#0a0a0b] light:bg-white transition-all duration-300',
        'fixed inset-y-0 left-0 z-40 md:relative',
        'transform md:transform-none',
        isMobileMenuOpen ? 'translate-x-0' : '-translate-x-full md:translate-x-0',
        isCollapsed ? 'w-64 md:w-16' : 'w-64'
      ]"
      role="navigation"
      aria-label="Main navigation"
    >
      <!-- Logo (hidden on mobile, shown in header instead) -->
      <div class="hidden md:flex h-12 items-center justify-between px-3 border-b border-white/[0.08] light:border-gray-200">
        <RouterLink to="/" class="flex items-center gap-2">
          <div class="h-7 w-7 rounded-lg bg-gradient-to-br from-emerald-500 to-green-600 flex items-center justify-center shadow-lg shadow-emerald-500/20">
            <MessageSquare class="h-4 w-4 text-white" />
          </div>
          <span
            v-if="!isCollapsed"
            class="font-semibold text-sm text-white light:text-gray-900"
          >
            Sampark Saathi
          </span>
        </RouterLink>
        <Button
          variant="ghost"
          size="icon"
          class="h-7 w-7 text-white/50 hover:text-white hover:bg-white/[0.08] light:text-gray-400 light:hover:text-gray-900 light:hover:bg-gray-100"
          :aria-label="isCollapsed ? $t('nav.expandSidebar') : $t('nav.collapseSidebar')"
          :aria-expanded="!isCollapsed"
          @click="toggleSidebar"
        >
          <ChevronLeft v-if="!isCollapsed" class="h-3.5 w-3.5" />
          <ChevronRight v-else class="h-3.5 w-3.5" />
        </Button>
      </div>
      <!-- Mobile logo spacer -->
      <div class="h-12 md:hidden" />

      <!-- Organization Switcher (Super Admin only) -->
      <OrganizationSwitcher :collapsed="isCollapsed" />

      <!-- Navigation -->
      <ScrollArea class="flex-1 py-2">
        <nav class="px-2" role="menubar">
          <template v-for="(section, sIdx) in mainSections" :key="section.label">
            <!-- Section header -->
            <div
              v-if="section.label && !isCollapsed"
              :class="['px-2.5 pt-4 pb-1 text-[10px] font-semibold uppercase tracking-wider text-white/30 light:text-gray-400', sIdx === 0 && 'pt-1']"
            >
              {{ $t(section.label) }}
            </div>
            <div v-else-if="sIdx > 0" :class="['my-2 mx-2.5 border-t border-white/[0.06] light:border-gray-200', isCollapsed && 'mx-1']" />

            <!-- Section items -->
            <div class="space-y-0.5">
              <template v-for="item in section.items" :key="item.path">
                <RouterLink
                  :to="item.path"
                  :class="[
                    'nav-active-indicator btn-press flex items-center gap-2.5 rounded-lg px-2.5 py-2 text-[13px] font-medium transition-all duration-200',
                    item.active
                      ? 'bg-white/[0.08] text-white light:bg-gray-100 light:text-gray-900'
                      : 'text-white/50 hover:text-white hover:bg-white/[0.06] light:text-gray-500 light:hover:text-gray-900 light:hover:bg-gray-50',
                    isCollapsed && 'md:justify-center md:px-2'
                  ]"
                  :data-active="item.active"
                  role="menuitem"
                  :aria-current="item.active ? 'page' : undefined"
                  @click="isMobileMenuOpen = false"
                >
                  <component :is="item.icon" class="h-4 w-4 shrink-0" aria-hidden="true" />
                  <span :class="isCollapsed && 'md:sr-only'">{{ $t(item.name) }}</span>
                </RouterLink>
    <aside data-sidebar :aria-label="t('nav.sidebar')">
      <!-- Current organization (logo + name); opens the organization menu -->
      <header>
        <OrganizationSwitcher />
      </header>

      <nav :aria-label="t('nav.mainNavigation')">
        <ul>
          <template v-for="section in mainSections" :key="section.label">
            <li v-if="section.label" role="presentation">
              <small class="text-lighter">{{ $t(section.label) }}</small>
            </li>
            <li v-for="item in section.items" :key="item.path">
              <RouterLink
                :to="item.path"
                :aria-current="item.active ? 'page' : undefined"
                @click="closeMobileSidebar"
              >
                <component :is="item.icon" :size="16" aria-hidden="true" />
                <span>{{ $t(item.name) }}</span>
              </RouterLink>

              <!-- Submenu items -->
              <ul v-if="item.children && item.active && item.path !== '/chatbot'">
                <li v-for="child in item.children" :key="child.path">
                  <RouterLink
                    :to="child.path"
                    :aria-current="route.path === child.path ? 'page' : undefined"
                    @click="closeMobileSidebar"
                  >
                    <component :is="child.icon" :size="14" aria-hidden="true" />
                    <span>{{ $t(child.name) }}</span>
                  </RouterLink>
                </li>
              </ul>
            </li>
          </template>
        </ul>
      </nav>

      <!-- Bottom-pinned navigation (Settings) -->
      <nav v-if="bottomSections.length > 0" data-pinned :aria-label="t('nav.secondaryNavigation')">
        <ul>
          <template v-for="section in bottomSections" :key="section.label">
            <li v-for="item in section.items" :key="item.path">
              <RouterLink
                :to="item.path"
                :aria-current="item.active ? 'page' : undefined"
                @click="closeMobileSidebar"
              >
                <component :is="item.icon" :size="16" aria-hidden="true" />
                <span>{{ $t(item.name) }}</span>
              </RouterLink>

              <ul v-if="item.children && item.active && item.path !== '/settings'">
                <li v-for="child in item.children" :key="child.path">
                  <RouterLink
                    :to="child.path"
                    :aria-current="route.path === child.path ? 'page' : undefined"
                    @click="closeMobileSidebar"
                  >
                    <component :is="child.icon" :size="14" aria-hidden="true" />
                    <span>{{ $t(child.name) }}</span>
                  </RouterLink>
                </li>
              </ul>
            </li>
          </template>
        </ul>
      </nav>

      <footer>
        <UserMenu @logout="handleLogout" />
      </footer>
    </aside>

    <!-- Main content -->
    <main id="main-content" class="scroll-y min-h-0">
      <div :class="isSettings ? 'settings-shell' : 'h-full'">
        <SettingsNav v-if="isSettings" />
        <div class="h-full min-h-0 min-w-0">
          <RouterView v-slot="{ Component, route: viewRoute }">
            <Transition name="page" mode="out-in">
              <component :is="Component" :key="viewRoute.meta.stableKey ? String(viewRoute.name) : viewRoute.path" />
            </Transition>
          </RouterView>
        </div>
      </div>
      <ActiveCallPanel />
      <ScrollToTop />
    </main>
  </div>
</template>
