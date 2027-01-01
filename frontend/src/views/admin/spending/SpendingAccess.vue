<template>
  <SpendingView v-if="allowed" />
</template>

<script setup lang="ts">
import { computed, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import SpendingView from './SpendingView.vue'

const auth = useAuthStore()
const router = useRouter()
const allowed = computed(() => auth.isAuthenticated && auth.isAdmin && auth.user?.subsite_id == null)
// Unmount even if a profile refresh revokes access without navigating.
watch(allowed, valid => {
  if (!valid && router.currentRoute.value.name === 'AdminSpending') {
    void router.replace(auth.isAuthenticated ? '/dashboard' : '/login')
  }
}, { immediate: true })
</script>
