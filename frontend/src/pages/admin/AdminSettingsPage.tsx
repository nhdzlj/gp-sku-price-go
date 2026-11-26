import { useEffect, useState } from 'react'
import http from '@/api/http'
import { useToast } from '@/context/ToastContext'

export function AdminSettingsPage() {
  const toast = useToast()
  const [configs, setConfigs] = useState<any[]>([])

  useEffect(() => {
    http.get('/admin/settings').then(({ data }) => setConfigs(data || []))
  }, [])

  const updateVal = (idx: number, val: string) => {
    setConfigs((prev) => prev.map((c, i) => (i === idx ? { ...c, configValue: val } : c)))
  }

  const save = async () => {
    await http.put('/admin/settings', configs)
    toast.success('系统配置已更新')
  }

  return (
    <div className="card overflow-hidden">
      <div className="card-header">
        <h2 className="text-sm font-semibold text-slate-900">缓存与系统配置</h2>
        <button onClick={save} className="btn btn-primary btn-sm">
          保存配置
        </button>
      </div>
      <div className="overflow-x-auto">
        <table className="w-full text-left text-xs">
          <thead className="border-b border-slate-200 bg-slate-50 text-slate-600">
            <tr>
              <th className="px-4 py-2.5">配置项</th>
              <th className="px-4 py-2.5">说明</th>
              <th className="px-4 py-2.5 w-64">配置值</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {configs.map((c, idx) => (
              <tr key={c.configKey}>
                <td className="px-4 py-2.5 font-mono font-medium">{c.configKey}</td>
                <td className="px-4 py-2.5 text-slate-600">{c.description}</td>
                <td className="px-4 py-2.5">
                  <input
                    className="input input-sm"
                    value={c.configValue}
                    onChange={(e) => updateVal(idx, e.target.value)}
                  />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}
