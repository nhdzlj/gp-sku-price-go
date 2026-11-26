import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import http from '@/api/http'

export function CatalogPage() {
  const navigate = useNavigate()
  const [q, setQ] = useState('')
  const [list, setList] = useState<any[]>([])

  const loadCatalog = async (keyword = q) => {
    const { data } = await http.get('/catalog', { params: { q: keyword } })
    setList(data || [])
  }

  useEffect(() => {
    loadCatalog('')
  }, [])

  return (
    <div className="card overflow-hidden">
      <div className="card-header flex-wrap gap-2">
        <h2 className="text-sm font-semibold text-slate-900">游戏与 SKU 常用库（自动沉淀）</h2>
        <div className="flex items-center gap-2">
          <input
            className="input input-sm w-56"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="搜索包名或 SKU"
            onKeyDown={(e) => e.key === 'Enter' && loadCatalog(q)}
          />
          <button onClick={() => loadCatalog(q)} className="btn btn-primary btn-sm">
            搜索
          </button>
        </div>
      </div>
      <div className="overflow-x-auto">
        <table className="w-full text-left text-xs">
          <thead className="border-b border-slate-200 bg-slate-50 text-slate-600">
            <tr>
              <th className="px-4 py-2.5">包名</th>
              <th className="px-4 py-2.5">SKU ID</th>
              <th className="px-4 py-2.5">类型</th>
              <th className="px-4 py-2.5">商品名称</th>
              <th className="px-4 py-2.5 w-28">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {list.map((row) => (
              <tr key={row.id} className="hover:bg-slate-50">
                <td className="px-4 py-2 text-slate-700">{row.packageName}</td>
                <td className="px-4 py-2 font-mono">{row.skuId}</td>
                <td className="px-4 py-2">
                  <span className="badge bg-slate-100 text-slate-700">{row.productType}</span>
                </td>
                <td className="px-4 py-2">{row.skuName || '-'}</td>
                <td className="px-4 py-2">
                  <button
                    onClick={() =>
                      navigate(
                        `/query?pkg=${encodeURIComponent(row.packageName)}&sku=${encodeURIComponent(row.skuId)}&type=${encodeURIComponent(row.productType)}`
                      )
                    }
                    className="btn btn-primary btn-sm"
                  >
                    去查价
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}
