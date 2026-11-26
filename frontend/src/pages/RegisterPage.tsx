import React, { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import http from '@/api/http'
import { useToast } from '@/context/ToastContext'

export function RegisterPage() {
  const navigate = useNavigate()
  const toast = useToast()
  const [form, setForm] = useState({ username: '', email: '', nickname: '', password: '' })
  const [loading, setLoading] = useState(false)

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setLoading(true)
    try {
      await http.post('/auth/register', form)
      toast.success('注册成功，请登录')
      navigate('/login')
    } catch (err: any) {
      toast.error(err.response?.data?.error || '注册失败')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="flex min-h-screen items-center justify-center bg-slate-900 p-4">
      <div className="w-full max-w-md rounded-2xl bg-white p-7 shadow-2xl">
        <h1 className="text-center text-xl font-bold text-slate-900">注册使用者账号</h1>
        <form onSubmit={onSubmit} className="mt-5 space-y-3.5">
          <div>
            <label className="mb-1 block text-xs font-medium text-slate-700">用户名（至少3位）</label>
            <input
              className="input"
              value={form.username}
              onChange={(e) => setForm({ ...form, username: e.target.value })}
              required
            />
          </div>
          <div>
            <label className="mb-1 block text-xs font-medium text-slate-700">邮箱</label>
            <input
              className="input"
              type="email"
              value={form.email}
              onChange={(e) => setForm({ ...form, email: e.target.value })}
            />
          </div>
          <div>
            <label className="mb-1 block text-xs font-medium text-slate-700">昵称</label>
            <input
              className="input"
              value={form.nickname}
              onChange={(e) => setForm({ ...form, nickname: e.target.value })}
            />
          </div>
          <div>
            <label className="mb-1 block text-xs font-medium text-slate-700">密码（至少6位）</label>
            <input
              className="input"
              type="password"
              value={form.password}
              onChange={(e) => setForm({ ...form, password: e.target.value })}
              required
            />
          </div>
          <button type="submit" disabled={loading} className="btn btn-primary w-full py-2.5">
            {loading ? '提交中...' : '立即注册'}
          </button>
        </form>
        <div className="mt-4 text-center text-xs text-blue-600">
          <Link to="/login" className="hover:underline">
            返回登录
          </Link>
        </div>
      </div>
    </div>
  )
}
