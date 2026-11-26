import { useEffect, useState } from 'react'
import http from '@/api/http'
import { useToast } from '@/context/ToastContext'

export function ProfilePage() {
  const toast = useToast()
  const [profile, setProfile] = useState<any>({})
  const [oldPassword, setOldPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')

  const loadProfile = async () => {
    const { data } = await http.get('/profile')
    setProfile(data || {})
  }

  useEffect(() => {
    loadProfile()
  }, [])

  const saveProfile = async () => {
    try {
      await http.put('/profile', { nickname: profile.nickname, email: profile.email })
      toast.success('个人资料已保存')
    } catch (e: any) {
      toast.error(e.response?.data?.error || '保存失败')
    }
  }

  const resetApiKey = async () => {
    const { data } = await http.post('/profile/api-key/reset')
    setProfile((prev: any) => ({ ...prev, apiKey: data.apiKey }))
    toast.success('API Key 已重置')
  }

  const changePassword = async () => {
    try {
      await http.put('/profile/password', { oldPassword, newPassword })
      toast.success('密码已修改')
      setOldPassword('')
      setNewPassword('')
    } catch (e: any) {
      toast.error(e.response?.data?.error || '修改失败')
    }
  }

  return (
    <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
      <div className="card">
        <div className="card-header">
          <h2 className="text-sm font-semibold text-slate-900">个人资料与配额</h2>
        </div>
        <div className="space-y-3.5 p-4 text-sm">
          <div>
            <span className="text-xs text-slate-500">用户名</span>
            <div className="mt-0.5 font-semibold text-slate-900">{profile.username || '-'}</div>
          </div>
          <div>
            <label className="mb-1 block text-xs font-medium text-slate-700">昵称</label>
            <input
              className="input"
              value={profile.nickname || ''}
              onChange={(e) => setProfile({ ...profile, nickname: e.target.value })}
            />
          </div>
          <div>
            <label className="mb-1 block text-xs font-medium text-slate-700">邮箱</label>
            <input
              className="input"
              value={profile.email || ''}
              onChange={(e) => setProfile({ ...profile, email: e.target.value })}
            />
          </div>
          <div className="flex gap-6 text-xs text-slate-600">
            <span>
              今日配额：<strong>{profile.usedQuotaToday ?? 0} / {profile.dailyQuota ?? 0}</strong>
            </span>
            <span>
              累计查价快照：<strong>{profile.totalQueries ?? 0}</strong>
            </span>
          </div>
          <div>
            <label className="mb-1 block text-xs font-medium text-slate-700">API Key</label>
            <div className="flex gap-2">
              <input className="input flex-1 font-mono text-xs" value={profile.apiKey || ''} readOnly />
              <button onClick={resetApiKey} className="btn btn-secondary">
                重置
              </button>
            </div>
          </div>
          <button onClick={saveProfile} className="btn btn-primary">
            保存资料
          </button>
        </div>
      </div>

      <div className="card h-fit">
        <div className="card-header">
          <h2 className="text-sm font-semibold text-slate-900">修改登录密码</h2>
        </div>
        <div className="space-y-3.5 p-4">
          <div>
            <label className="mb-1 block text-xs font-medium text-slate-700">原密码</label>
            <input
              className="input"
              type="password"
              value={oldPassword}
              onChange={(e) => setOldPassword(e.target.value)}
            />
          </div>
          <div>
            <label className="mb-1 block text-xs font-medium text-slate-700">新密码（至少6位）</label>
            <input
              className="input"
              type="password"
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
            />
          </div>
          <button onClick={changePassword} className="btn btn-primary">
            确认修改
          </button>
        </div>
      </div>
    </div>
  )
}
