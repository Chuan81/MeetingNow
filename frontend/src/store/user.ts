import { defineStore } from 'pinia'

interface User {
  id: number
  username: string
  role: 'employee' | 'admin'
}

function loadUser(): User | null {
  try {
    const user = JSON.parse(localStorage.getItem('user') || 'null')
    if (user?.id && typeof user.username === 'string' && ['employee', 'admin'].includes(user.role)) return user
  } catch {
    localStorage.removeItem('user')
  }
  return null
}

export const useUserStore = defineStore('user', {
  state: () => ({ user: loadUser(), token: localStorage.getItem('token') || '' }),
  actions: {
    setLogin(user: User, token: string) {
      this.user = user
      this.token = token
      localStorage.setItem('user', JSON.stringify(user))
      localStorage.setItem('token', token)
    },
    logout() {
      this.user = null
      this.token = ''
      localStorage.removeItem('user')
      localStorage.removeItem('token')
    },
  },
})
