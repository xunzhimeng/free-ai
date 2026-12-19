<template>
  <div class="relative min-h-screen lg:h-screen lg:overflow-hidden bg-[var(--v6-canvas)] text-[color:var(--v6-ink)] transition-colors duration-300"
    :class="{ 'customer-layout': !isAdmin }">
    <!-- v6 流璃 Iridescent Silk Aurora Backdrop (static radial gradients; solid fallback when glass='off' / reduced transparency) -->
    <div
      class="v6-silk-bg customer-mesh"
      aria-hidden="true"
    ></div>

    <!-- Sidebar -->
    <AppSidebar />

    <!-- Main Content Area -->
    <div
      class="app-content relative z-10 min-h-screen lg:flex lg:h-screen lg:flex-col lg:overflow-hidden transition-all duration-300"
      :class="[sidebarCollapsed ? 'lg:ml-[84px]' : 'lg:ml-[268px]']"
    >
      <!-- Header -->
      <AppHeader />

      <!-- Main Content (no z-index so non-teleported fixed z-50 modals rise cleanly above header/sidebar) -->
      <main class="p-4 md:p-[var(--density-main-p,1.5rem)] lg:flex-1 lg:min-h-0 lg:overflow-y-auto lg:px-5 lg:pb-5 lg:pt-4">
        <slot />
      </main>
    </div>
  </div>
</template>

<script setup lang="ts">
import '@/styles/onboarding.css'
import '@/styles/customer-mobile.css'
import '@/styles/customer-workspace.css'
import { computed, onMounted } from 'vue'
import { useAppStore } from '@/stores'
import { useAuthStore } from '@/stores/auth'
import { useOnboardingTour } from '@/composables/useOnboardingTour'
import { useOnboardingStore } from '@/stores/onboarding'
import AppSidebar from './AppSidebar.vue'
import AppHeader from './AppHeader.vue'

const appStore = useAppStore()
const authStore = useAuthStore()
const sidebarCollapsed = computed(() => appStore.sidebarCollapsed)
const isAdmin = computed(() => authStore.user?.role === 'admin')

const { replayTour } = useOnboardingTour({
  storageKey: isAdmin.value ? 'admin_guide' : 'user_guide',
  autoStart: true
})

const onboardingStore = useOnboardingStore()

onMounted(() => {
  onboardingStore.setReplayCallback(replayTour)
})

defineExpose({ replayTour })
</script>
