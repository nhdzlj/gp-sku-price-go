import { useEffect, useState } from 'react'
import http from '@/api/http'
import { Modal } from '@/components/Modal'
import { useToast } from '@/context/ToastContext'

export function AdminRolesPage() {
  const toast = useToast()
  const [roles, setRoles] = useState<any[]>([])
  const [allMenus, setAllMenus] = useState<any[]>([])
  const [currentRole, setCurrentRole] = useState<any>(null)
  const [selectedIds, setSelectedIds] = useState<number[]>([])

  const loadAll = async () => {
    const [r1, r2] = await Promise.all([http.get('/admin/roles'), http.get('/admin/menus')])
    setRoles(r1.data || [])
    setAllMenus(r2.data || [])
  }

  useEffect(() => {
    loadAll()
  }, [])

  const openAssign = (role: any) => {
    setCurrentRole(role)
    setSelectedIds((role.menus || []).map((m: any) => m.id))
  }

  const toggleMenu = (id: number) => {
    setSelectedIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]))
  }

  const saveAssign = async () => {
    await http.put(`/admin/roles/${currentRole.id}/menus`, { menuIds: selectedIds })
    toast.success('权限已保存')
    setCurrentRole(null)
    loadAll()
  }

  return (
    <div className="card overflow-hidden">
      <div className="card-header">
        <h2 className="text-sm font-semibold text-slate-900">角色与权限管理（RBAC）</h2>
      </div>
      <div className="overflow-x-auto">
        <table className="w-full text-left text-xs">
          <thead className="border-b border-slate-200 bg-slate-50 text-slate-600">
            <tr>
              <th className="px-4 py-2.5">ID</th>
              <th className="px-4 py-2.5">角色编码</th>
              <th className="px-4 py-2.5">角色名称</th>
              <th className="px-4 py-2.5">数据范围</th>
              <th className="px-4 py-2.5">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {roles.map((r) => (
              <tr key={r.id} className="hover:bg-slate-50">
                <td className="px-4 py-2.5">{r.id}</td>
                <td className="px-4 py-2.5 font-mono">{r.roleCode}</td>
                <td className="px-4 py-2.5 font-medium">{r.roleName}</td>
                <td className="px-4 py-2.5">{r.dataScope === 1 ? '全局数据' : '仅本人数据'}</td>
                <td className="px-4 py-2.5">
                  <button onClick={() => openAssign(r)} className="btn btn-primary btn-sm">
                    分配菜单/按钮权限
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <Modal
        open={Boolean(currentRole)}
        title={`分配权限 - ${currentRole?.roleName || ''}`}
        onClose={() => setCurrentRole(null)}
        maxWidth="max-w-lg"
        footer={
          <div className="ml-auto flex gap-2">
            <button onClick={() => setCurrentRole(null)} className="btn btn-secondary">
              取消
            </button>
            <button onClick={saveAssign} className="btn btn-primary">
              保存权限
            </button>
          </div>
        }
      >
        <div className="space-y-2 text-xs">
          {allMenus.map((m) => (
            <label key={m.id} className="flex cursor-pointer items-center gap-2 rounded p-1.5 hover:bg-slate-50">
              <input
                type="checkbox"
                checked={selectedIds.includes(m.id)}
                onChange={() => toggleMenu(m.id)}
                className="h-3.5 w-3.5 rounded border-slate-300 text-blue-600"
              />
              <span>
                [{m.menuType === 'C' ? '页面' : '按钮'}] {m.title} <code className="text-slate-500">({m.permCode})</code>
              </span>
            </label>
          ))}
        </div>
      </Modal>
    </div>
  )
}
