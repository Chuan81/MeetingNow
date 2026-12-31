import { watch } from 'vue'
import { useUserStore } from './store/user'

export function useRealtime() {
  const store = useUserStore()
  watch(
    () => store.user && store.token,
    (token, _, onCleanup) => {
      if (!token) return
      const jwt = token

      let socket: WebSocket | undefined
      let retry: number | undefined
      let watchdog: number | undefined
      let polling: number | undefined
      let delay = 1000
      const refresh = () => window.dispatchEvent(new Event('meetingnow:refresh'))

      function disconnect() {
        window.clearTimeout(watchdog)
        const previous = socket
        socket = undefined
        previous?.close()
      }

      function reconnect() {
        disconnect()
        polling ??= window.setInterval(refresh, 15000)
        retry = window.setTimeout(connect, delay + Math.random() * 500)
        delay = Math.min(delay * 2, 30000)
      }

      function connect() {
        const protocol = location.protocol === 'https:' ? 'wss:' : 'ws:'
        try {
          socket = new WebSocket(`${protocol}//${location.host}/api/events`)
        } catch {
          reconnect()
          return
        }
        const ws = socket
        watchdog = window.setTimeout(reconnect, 10000)
        ws.onopen = () => {
          if (socket === ws) ws.send(jwt)
        }
        ws.onerror = ws.onclose = () => {
          if (socket === ws) reconnect()
        }
        ws.onmessage = ({ data }) => {
          if (socket !== ws) return
          if (data === 'ping') ws.send('pong')
          if (data === 'ready' || data === 'ping') {
            window.clearTimeout(watchdog)
            watchdog = window.setTimeout(reconnect, 45000)
          }
          if (data === 'ready') {
            delay = 1000
            window.clearInterval(polling)
            polling = undefined
          }
          // Catch changes missed while disconnected, including the initial handshake.
          if (data === 'ready' || data === 'refresh') refresh()
        }
      }

      onCleanup(() => {
        window.clearTimeout(retry)
        window.clearInterval(polling)
        disconnect()
      })
      connect()
    },
    { immediate: true },
  )
}
