import { useEffect, useState } from 'react'
import http from '@/api/http'

const CARDS = [
  { key: 'totalUsers', label: '注册使用者数' },
  { key: 'totalSnapshots', label: '累计查价快照' },
  { key: 'totalCatalogSkus', label: '收录 SKU 数' },
  { key: 'enabledGpAccounts', label: '可用 Google 账号' },
  { key: 'totalProxies', label: '代理节点数' }
]

export function DashboardPage() {
  const [stats, setStats] = useState<Record<string, number>>({})

  useEffect(() => {
    http.get('/admin/dashboard').then(({ data }) => setStats(data || {}))
  }, [])

  return (
    <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-5">
      {CARDS.map((c) => (
        <div key={c.key} className="card p-4 transition hover:shadow-md">
          <div className="text-xs font-medium text-slate-500">{c.label}</div>
          <div className="mt-2 text-2xl font-bold text-slate-900">{stats[c.key] ?? 0}</div>
        </div>
      ))}
    </div>
  )
}
