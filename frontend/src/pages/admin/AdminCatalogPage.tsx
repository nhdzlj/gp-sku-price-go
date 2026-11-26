import { useEffect, useState } from 'react'
import http from '@/api/http'
import { Modal } from '@/components/Modal'

export function AdminCatalogPage() {
  const [list, setList] = useState<any[]>([])
  const [open, setOpen] = useState(false)
  const [form, setForm] = useState({ packageName: '', skuId: '', productType: 'INAPP', skuName: '' })

  const load = async () => {
    const { data } = await http.get('/catalog')
    setList(data || [])
  }

  useEffect(() => {
    load()
  }, [])

  const add = async () => {
    await http.post('/admin/catalog', form)
    setOpen(false)
    setForm({ packageName: '', skuId: '', productType: 'INAPP', skuName: '' })
    load()
  }

  const remove = async (id: number) => {
    await http.delete(`/admin/catalog/${id}`)
    load()
  }

  return (
    <div className="card overflow-hidden">
      <div className="card-header">
        <h2 className="text-sm font-semibold text-slate-900">SKU 映射库管理</h2>
        <button onClick={() => setOpen(true)} className="btn btn-primary btn-sm">
          新增映射
        </button>
      </div>
      <div className="overflow-x-auto">
        <table className="w-full text-left text-xs">
          <thead className="border-b border-slate-200 bg-slate-50 text-slate-600">
            <tr>
              <th className="px-4 py-2.5">ID</th>
              <th className="px-4 py-2.5">包名</th>
              <th className="px-4 py-2.5">SKU ID</th>
              <th className="px-4 py-2.5">类型</th>
              <th className="px-4 py-2.5">商品名称</th>
              <th className="px-4 py-2.5">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {list.map((row) => (
              <tr key={row.id} className="hover:bg-slate-50">
                <td className="px-4 py-2">{row.id}</td>
                <td className="px-4 py-2">{row.packageName}</td>
                <td className="px-4 py-2 font-mono">{row.skuId}</td>
                <td className="px-4 py-2">{row.productType}</td>
                <td className="px-4 py-2">{row.skuName || '-'}</td>
                <td className="px-4 py-2">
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
        title="新增 SKU 映射"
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
            <label className="mb-1 block font-medium text-slate-700">包名</label>
            <input className="input" value={form.packageName} onChange={(e) => setForm({ ...form, packageName: e.target.value })} />
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">SKU ID</label>
            <input className="input" value={form.skuId} onChange={(e) => setForm({ ...form, skuId: e.target.value })} />
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">类型</label>
            <select className="input" value={form.productType} onChange={(e) => setForm({ ...form, productType: e.target.value })}>
              <option value="INAPP">INAPP</option>
              <option value="SUBS">SUBS</option>
            </select>
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">商品名称</label>
            <input className="input" value={form.skuName} onChange={(e) => setForm({ ...form, skuName: e.target.value })} />
          </div>
        </div>
      </Modal>
    </div>
  )
}
