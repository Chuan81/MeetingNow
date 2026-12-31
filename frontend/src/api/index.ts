import axios from 'axios'
import { ElMessage } from 'element-plus'
import { useUserStore } from '../store/user'

const service = axios.create({ baseURL: '/api', timeout: 10000 })

service.interceptors.request.use(config => {
  const { token } = useUserStore()
  if (token && !['/users/login', '/users/register'].includes(config.url ?? '')) config.headers.Authorization = 'Bearer ' + token
  return config
})

function fail(code: number, message: string, authorization?: unknown) {
  const session = useUserStore()
  if (code === 401 && session.token && authorization === 'Bearer ' + session.token) {
    session.logout()
    window.location.replace('/login?next=' + encodeURIComponent(window.location.pathname))
  } else {
    ElMessage.error({ message, grouping: true })
  }
  return Promise.reject(new Error(message))
}

// Older servers report business errors in the JSON envelope with HTTP 200.
service.interceptors.response.use(
  ({data, config}) => data.code === 0 ? data : fail(data.code, data.msg || '请求失败', config.headers.Authorization),
  error => fail(error.response?.status, error.response?.data?.msg || '连接失败，请检查网络后重试', error.config?.headers?.Authorization),
)

export default service
