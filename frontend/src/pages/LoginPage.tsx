import React, { useEffect, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import http from '@/api/http'
import { useAuth } from '@/context/AuthContext'
import { useToast } from '@/context/ToastContext'

export function LoginPage() {
  const navigate = useNavigate()
  const { setToken, fetchMe } = useAuth()
  const toast = useToast()

  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [captchaUuid, setCaptchaUuid] = useState('')
  const [captchaCode, setCaptchaCode] = useState('')
  const [captchaDisplay, setCaptchaDisplay] = useState('刷新')
  const [loading, setLoading] = useState(false)

  const loadCaptcha = async () => {
    try {
      const { data } = await http.get('/auth/captcha')
      setCaptchaUuid(data.uuid)
      setCaptchaDisplay(data.code)
    } catch {
      setCaptchaDisplay('重试')
    }
  }

  useEffect(() => {
    loadCaptcha()
  }, [])

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setLoading(true)
    try {
      const { data } = await http.post('/auth/login', {
        username,
        password,
        captchaUuid,
        captchaCode
      })
      setToken(data.token)
      await fetchMe()
      navigate('/query')
    } catch (err: any) {
      toast.error(err.response?.data?.error || '登录失败')
      loadCaptcha()
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="flex min-h-screen items-center justify-center bg-slate-900 p-4">
      <div className="w-full max-w-md rounded-2xl bg-white p-7 shadow-2xl">
        <h1 className="text-center text-xl font-bold text-slate-900">Google Play SKU 查价系统</h1>
        <p className="mt-1 text-center text-xs text-slate-500">React + Go 高性能重构版</p>
        <form onSubmit={onSubmit} className="mt-6 space-y-4">
          <div>
            <label className="mb-1 block text-xs font-medium text-slate-700">用户名 / 邮箱</label>
            <input
              className="input"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              placeholder="admin / demo"
              required
            />
          </div>
          <div>
            <label className="mb-1 block text-xs font-medium text-slate-700">密码</label>
            <input
              className="input"
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="请输入密码"
              required
            />
          </div>
          <div>
            <label className="mb-1 block text-xs font-medium text-slate-700">验证码</label>
            <div className="flex gap-2">
              <input
                className="input flex-1"
                value={captchaCode}
                onChange={(e) => setCaptchaCode(e.target.value)}
                placeholder="输入右侧数字"
                required
              />
              <button
                type="button"
                onClick={loadCaptcha}
                className="btn btn-secondary min-w-[96px] font-mono text-base font-bold tracking-widest"
                title="点击刷新验证码"
              >
                {captchaDisplay}
              </button>
            </div>
          </div>
          <button type="submit" disabled={loading} className="btn btn-primary w-full py-2.5">
            {loading ? '登录中...' : '登录'}
          </button>
        </form>
        <div className="mt-4 flex justify-between text-xs text-blue-600">
          <Link to="/register" className="hover:underline">
            注册新账号
          </Link>
          <Link to="/forgot-password" className="hover:underline">
            忘记密码？
          </Link>
        </div>
      </div>
    </div>
  )
}
