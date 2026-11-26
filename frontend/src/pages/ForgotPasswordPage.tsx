import React, { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import http from '@/api/http'
import { useToast } from '@/context/ToastContext'

export function ForgotPasswordPage() {
  const navigate = useNavigate()
  const toast = useToast()
  const [form, setForm] = useState({ email: '', newPassword: '' })
  const [loading, setLoading] = useState(false)

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setLoading(true)
    try {
      await http.post('/auth/reset-password', form)
      toast.success('密码已重置')
      navigate('/login')
    } catch (err: any) {
      toast.error(err.response?.data?.error || '重置失败')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="flex min-h-screen items-center justify-center bg-slate-900 p-4">
      <div className="w-full max-w-md rounded-2xl bg-white p-7 shadow-2xl">
        <h1 className="text-center text-xl font-bold text-slate-900">找回 / 重置密码</h1>
        <form onSubmit={onSubmit} className="mt-5 space-y-4">
          <div>
            <label className="mb-1 block text-xs font-medium text-slate-700">绑定邮箱</label>
            <input
              className="input"
              type="email"
              value={form.email}
              onChange={(e) => setForm({ ...form, email: e.target.value })}
              required
            />
          </div>
          <div>
            <label className="mb-1 block text-xs font-medium text-slate-700">新密码（至少6位）</label>
            <input
              className="input"
              type="password"
              value={form.newPassword}
              onChange={(e) => setForm({ ...form, newPassword: e.target.value })}
              required
            />
          </div>
          <button type="submit" disabled={loading} className="btn btn-primary w-full py-2.5">
            {loading ? '提交中...' : '重置密码'}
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
