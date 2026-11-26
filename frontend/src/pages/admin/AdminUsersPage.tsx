import { useEffect, useState } from 'react'
import http from '@/api/http'
import { Modal } from '@/components/Modal'
import { useToast } from '@/context/ToastContext'

export function AdminUsersPage() {
  const toast = useToast()
  const [users, setUsers] = useState<any[]>([])
  const [open, setOpen] = useState(false)
  const [form, setForm] = useState({
    username: '',
    password: '',
    email: '',
    roleCode: 'user',
    dailyQuota: 100,
    allowedCountries: '*'
  })

  const loadUsers = async () => {
    const { data } = await http.get('/admin/users')
    setUsers(data || [])
  }

  useEffect(() => {
    loadUsers()
  }, [])

  const createUser = async () => {
    try {
      await http.post('/admin/users', form)
      toast.success('已创建使用者')
      setOpen(false)
      setForm({ username: '', password: '', email: '', roleCode: 'user', dailyQuota: 100, allowedCountries: '*' })
      loadUsers()
    } catch (e: any) {
      toast.error(e.response?.data?.error || '创建失败')
    }
  }

  const toggleStatus = async (row: any) => {
    await http.put(`/admin/users/${row.id}`, { status: row.status === 1 ? 0 : 1 })
    loadUsers()
  }

  return (
    <div className="card overflow-hidden">
      <div className="card-header">
        <h2 className="text-sm font-semibold text-slate-900">使用者账号管理</h2>
        <button onClick={() => setOpen(true)} className="btn btn-primary btn-sm">
          新增使用者
        </button>
      </div>
      <div className="overflow-x-auto">
        <table className="w-full text-left text-xs">
          <thead className="border-b border-slate-200 bg-slate-50 text-slate-600">
            <tr>
              <th className="px-4 py-2.5">ID</th>
              <th className="px-4 py-2.5">用户名</th>
              <th className="px-4 py-2.5">昵称</th>
              <th className="px-4 py-2.5">邮箱</th>
              <th className="px-4 py-2.5">日配额</th>
              <th className="px-4 py-2.5">允许国家</th>
              <th className="px-4 py-2.5">状态</th>
              <th className="px-4 py-2.5">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {users.map((u) => (
              <tr key={u.id} className="hover:bg-slate-50">
                <td className="px-4 py-2.5">{u.id}</td>
                <td className="px-4 py-2.5 font-semibold text-slate-900">{u.username}</td>
                <td className="px-4 py-2.5">{u.nickname || '-'}</td>
                <td className="px-4 py-2.5 text-slate-600">{u.email || '-'}</td>
                <td className="px-4 py-2.5">{u.dailyQuota}</td>
                <td className="px-4 py-2.5 font-mono">{u.allowedCountries}</td>
                <td className="px-4 py-2.5">
                  <span
                    className={`badge ${
                      u.status === 1 ? 'bg-emerald-100 text-emerald-700' : 'bg-red-100 text-red-700'
                    }`}
                  >
                    {u.status === 1 ? '正常' : '冻结'}
                  </span>
                </td>
                <td className="px-4 py-2.5">
                  <button onClick={() => toggleStatus(u)} className="btn btn-secondary btn-sm">
                    {u.status === 1 ? '冻结' : '解冻'}
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <Modal
        open={open}
        title="新增使用者"
        onClose={() => setOpen(false)}
        footer={
          <div className="ml-auto flex gap-2">
            <button onClick={() => setOpen(false)} className="btn btn-secondary">
              取消
            </button>
            <button onClick={createUser} className="btn btn-primary">
              创建
            </button>
          </div>
        }
      >
        <div className="space-y-3 text-xs">
          <div>
            <label className="mb-1 block font-medium text-slate-700">用户名</label>
            <input className="input" value={form.username} onChange={(e) => setForm({ ...form, username: e.target.value })} />
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">密码</label>
            <input className="input" type="password" value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} />
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">邮箱</label>
            <input className="input" value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} />
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">角色</label>
            <select className="input" value={form.roleCode} onChange={(e) => setForm({ ...form, roleCode: e.target.value })}>
              <option value="user">普通使用者</option>
              <option value="vip">VIP 使用者</option>
              <option value="ops">运营/运维</option>
            </select>
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">日配额</label>
            <input
              className="input"
              type="number"
              min={1}
              value={form.dailyQuota}
              onChange={(e) => setForm({ ...form, dailyQuota: Number(e.target.value) || 1 })}
            />
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">允许国家</label>
            <input className="input" value={form.allowedCountries} onChange={(e) => setForm({ ...form, allowedCountries: e.target.value })} />
          </div>
        </div>
      </Modal>
    </div>
  )
}
