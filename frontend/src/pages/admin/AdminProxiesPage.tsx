import { useEffect, useState } from 'react'
import http from '@/api/http'
import { Modal } from '@/components/Modal'

export function AdminProxiesPage() {
  const [list, setList] = useState<any[]>([])
  const [open, setOpen] = useState(false)
  const [form, setForm] = useState({ countryCode: 'US', proxyUrl: '' })

  const load = async () => {
    const { data } = await http.get('/admin/proxies')
    setList(data || [])
  }

  useEffect(() => {
    load()
  }, [])

  const add = async () => {
    await http.post('/admin/proxies', form)
    setOpen(false)
    setForm({ countryCode: 'US', proxyUrl: '' })
    load()
  }

  const remove = async (id: number) => {
    await http.delete(`/admin/proxies/${id}`)
    load()
  }

  return (
    <div className="card overflow-hidden">
      <div className="card-header">
        <h2 className="text-sm font-semibold text-slate-900">代理 IP 池管理</h2>
        <button onClick={() => setOpen(true)} className="btn btn-primary btn-sm">
          新增代理
        </button>
      </div>
      <div className="overflow-x-auto">
        <table className="w-full text-left text-xs">
          <thead className="border-b border-slate-200 bg-slate-50 text-slate-600">
            <tr>
              <th className="px-4 py-2.5">ID</th>
              <th className="px-4 py-2.5">国家</th>
              <th className="px-4 py-2.5">代理地址</th>
              <th className="px-4 py-2.5">更新时间</th>
              <th className="px-4 py-2.5">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {list.map((row) => (
              <tr key={row.id} className="hover:bg-slate-50">
                <td className="px-4 py-2.5">{row.id}</td>
                <td className="px-4 py-2.5 font-semibold">{row.countryCode}</td>
                <td className="px-4 py-2.5 font-mono">{row.proxyUrl}</td>
                <td className="px-4 py-2.5 text-slate-500">
                  {row.lastCheckedAt ? String(row.lastCheckedAt).replace('T', ' ').slice(0, 19) : '-'}
                </td>
                <td className="px-4 py-2.5">
                  <button onClick={() => remove(row.id)} className="btn btn-danger-outline btn-sm">
                    删除
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <Modal
        open={open}
        title="新增代理"
        onClose={() => setOpen(false)}
        footer={
          <div className="ml-auto flex gap-2">
            <button onClick={() => setOpen(false)} className="btn btn-secondary">
              取消
            </button>
            <button onClick={add} className="btn btn-primary">
              保存
            </button>
          </div>
        }
      >
        <div className="space-y-3 text-xs">
          <div>
            <label className="mb-1 block font-medium text-slate-700">国家代码</label>
            <input className="input" value={form.countryCode} onChange={(e) => setForm({ ...form, countryCode: e.target.value })} placeholder="US" />
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">代理 URL</label>
            <input className="input" value={form.proxyUrl} onChange={(e) => setForm({ ...form, proxyUrl: e.target.value })} placeholder="http://host.docker.internal:7890" />
          </div>
        </div>
      </Modal>
    </div>
  )
}
