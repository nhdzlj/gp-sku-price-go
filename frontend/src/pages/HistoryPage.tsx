import { useEffect, useState } from 'react'
import { RefreshCw } from 'lucide-react'
import http from '@/api/http'

export function HistoryPage() {
  const [items, setItems] = useState<any[]>([])
  const [page, setPage] = useState(0)
  const [totalPages, setTotalPages] = useState(1)
  const [totalElements, setTotalElements] = useState(0)

  const loadHistory = async (targetPage = page) => {
    const { data } = await http.get('/history', { params: { page: targetPage, size: 20 } })
    setItems(data.content || [])
    setTotalPages(Math.max(1, data.totalPages || 1))
    setTotalElements(data.totalElements || 0)
    setPage(data.number || 0)
  }

  useEffect(() => {
    loadHistory(0)
  }, [])

  return (
    <div className="card overflow-hidden">
      <div className="card-header">
        <div>
          <h2 className="text-sm font-semibold text-slate-900">查询历史与价格快照</h2>
          <p className="text-xs text-slate-500">共 {totalElements} 条快照记录</p>
        </div>
        <button onClick={() => loadHistory(page)} className="btn btn-secondary btn-sm">
          <RefreshCw className="h-3.5 w-3.5" />
          刷新
        </button>
      </div>
      <div className="overflow-x-auto">
        <table className="w-full text-left text-xs">
          <thead className="border-b border-slate-200 bg-slate-50 text-slate-600">
            <tr>
              <th className="px-4 py-2.5">国家</th>
              <th className="px-4 py-2.5">包名</th>
              <th className="px-4 py-2.5">SKU ID</th>
              <th className="px-4 py-2.5">类型</th>
              <th className="px-4 py-2.5">价格</th>
              <th className="px-4 py-2.5">币种</th>
              <th className="px-4 py-2.5">来源</th>
              <th className="px-4 py-2.5">采集时间</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {items.map((r) => (
              <tr key={r.id} className="hover:bg-slate-50">
                <td className="px-4 py-2 font-semibold">{r.countryCode}</td>
                <td className="px-4 py-2 text-slate-600">{r.packageName}</td>
                <td className="px-4 py-2 font-mono">{r.skuId}</td>
                <td className="px-4 py-2">{r.productType}</td>
                <td className="px-4 py-2 font-semibold text-emerald-700">{r.price ?? '-'}</td>
                <td className="px-4 py-2">{r.currencyCode || '-'}</td>
                <td className="px-4 py-2">
                  <span className="badge bg-slate-100 text-slate-700">{r.source}</span>
                </td>
                <td className="px-4 py-2 text-slate-500">
                  {r.fetchedAt ? String(r.fetchedAt).replace('T', ' ').slice(0, 19) : '-'}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className="flex items-center justify-between border-t border-slate-100 px-4 py-3 text-xs text-slate-600">
        <span>
          第 {page + 1} / {totalPages} 页
        </span>
        <div className="flex gap-2">
          <button
            disabled={page <= 0}
            onClick={() => loadHistory(page - 1)}
            className="btn btn-secondary btn-sm"
          >
            上一页
          </button>
          <button
            disabled={page + 1 >= totalPages}
            onClick={() => loadHistory(page + 1)}
            className="btn btn-secondary btn-sm"
          >
            下一页
          </button>
        </div>
      </div>
    </div>
  )
}
