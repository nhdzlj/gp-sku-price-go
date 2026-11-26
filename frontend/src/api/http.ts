import axios from 'axios'

const http = axios.create({
  baseURL: '/api',
  timeout: 180000
})

http.interceptors.request.use((config) => {
  const token = localStorage.getItem('gp_token')
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

http.interceptors.response.use(
  (resp) => resp,
  (err) => {
    if (err.response?.status === 401) {
      localStorage.removeItem('gp_token')
      const path = window.location.pathname
      if (path !== '/login' && path !== '/register' && path !== '/forgot-password') {
        window.location.href = '/login'
      }
    }
    return Promise.reject(err)
  }
)

export default http
