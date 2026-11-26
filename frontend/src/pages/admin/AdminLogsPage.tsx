import { useEffect, useState } from 'react'
import { RefreshCw } from 'lucide-react'
import http from '@/api/http'

export function AdminLogsPage() {
  const [logs, setLogs] = useState<any[]>([])

  const load = async () => {
    const { data } = await http.get('/admin/logs')
    setLogs(data.content || [])
  }

  useEffect(() => {
    load()
  }, [])

  return (
    <div className="card overflow-hidden">
      <div className="card-header">
        <h2 className="text-sm font-semibold text-slate-900">操作与安全审计日志</h2>
        <button onClick={load} className="btn btn-secondary btn-sm">
          <RefreshCw className="h-3.5 w-3.5" />
          刷新
        </button>
      </div>
      <div className="overflow-x-auto">
        <table className="w-full text-left text-xs">
          <thead className="border-b border-slate-200 bg-slate-50 text-slate-600">
            <tr>
              <th className="px-4 py-2.5">ID</th>
              <th className="px-4 py-2.5">操作人</th>
              <th className="px-4 py-2.5">动作</th>
              <th className="px-4 py-2.5">目标</th>
              <th className="px-4 py-2.5">详情</th>
              <th className="px-4 py-2.5">IP</th>
              <th className="px-4 py-2.5">时间</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {logs.map((l) => (
              <tr key={l.id} className="hover:bg-slate-50">
                <td className="px-4 py-2">{l.id}</td>
                <td className="px-4 py-2 font-medium">{l.username}</td>
                <td className="px-4 py-2 font-mono">{l.action}</td>
                <td className="px-4 py-2">{l.target}</td>
                <td className="px-4 py-2">{l.detail}</td>
                <td className="px-4 py-2 font-mono">{l.ip}</td>
                <td className="px-4 py-2 text-slate-500">
                  {l.createdAt ? String(l.createdAt).replace('T', ' ').slice(0, 19) : '-'}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}
