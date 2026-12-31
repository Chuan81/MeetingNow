<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Moon, Sunny } from '@element-plus/icons-vue'

const root = document.documentElement
const dark = ref(root.classList.contains('dark'))
const label = computed(() => dark.value ? '切换到浅色主题' : '切换到深色主题')

function apply(isDark: boolean) {
  dark.value = isDark
  root.classList.toggle('dark', isDark)
}

function toggle() {
  apply(!dark.value)
  try {
    localStorage.setItem('meetingnow:theme', dark.value ? 'dark' : 'light')
  } catch {
    // Keep the current tab usable if storage is read-only.
  }
}

function sync(event: StorageEvent) {
  if (event.key === 'meetingnow:theme' || event.key === null) apply(event.newValue !== 'light')
}

onMounted(() => window.addEventListener('storage', sync))
onUnmounted(() => window.removeEventListener('storage', sync))
</script>

<template>
  <button type="button" class="theme-toggle" :aria-label="label" :title="label" @click="toggle">
    <Sunny v-if="dark" aria-hidden="true" />
    <Moon v-else aria-hidden="true" />
  </button>
</template>

<style scoped>
.theme-toggle {
  display: grid;
  place-items: center;
  width: 36px;
  height: 36px;
  flex: none;
  cursor: pointer;
  color: var(--el-color-primary);
  border: 1px solid var(--line);
  background: var(--surface);
  border-radius: 50%;
}
.theme-toggle:hover { background: var(--active); }
.theme-toggle:focus-visible { outline: 2px solid currentColor; outline-offset: 2px; }
svg { width: 19px; height: 19px; }
</style>
