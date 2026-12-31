import { onMounted, onUnmounted } from 'vue'

export function useRefresh(refresh: () => void) {
  onMounted(() => window.addEventListener('meetingnow:refresh', refresh))
  onUnmounted(() => window.removeEventListener('meetingnow:refresh', refresh))
}
