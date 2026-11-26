import { useEffect, useState } from 'react'
import { Download, RefreshCw } from 'lucide-react'
import http from '@/api/http'
import { Modal } from '@/components/Modal'
import { useToast } from '@/context/ToastContext'

export function BatchTasksPage() {
  const toast = useToast()
  const [taskName, setTaskName] = useState('批量查价任务')
  const [rawLines, setRawLines] = useState('')
  const [tasks, setTasks] = useState<any[]>([])
  const [detailTask, setDetailTask] = useState<any>(null)

  const loadTasks = async () => {
    try {
      const { data } = await http.get('/batch-tasks')
      setTasks(data || [])
    } catch (e: any) {
      toast.error(e.response?.data?.error || '加载批量任务失败')
    }
  }

  useEffect(() => {
    loadTasks()
  }, [])

  const submitBatch = async () => {
    const items = rawLines
      .split('\n')
      .map((l) => l.trim())
      .filter(Boolean)
      .map((line) => {
        const [package_name = '', sku_id = '', product_type = 'INAPP', country_code = 'US'] = line
          .split(',')
          .map((s) => s.trim())
        return { package_name, sku_id, product_type, country_code }
      })
    if (!items.length) {
      toast.warning('请填写至少一行任务')
      return
    }
    try {
      await http.post('/batch-tasks', { taskName, items })
      toast.success('批量任务已提交')
      setRawLines('')
      loadTasks()
    } catch (e: any) {
      toast.error(e.response?.data?.error || '提交失败')
    }
  }

  const parseResultRows = (task: any): any[] => {
    if (!task?.resultJson) return []
    try {
      return JSON.parse(task.resultJson)
    } catch {
      return []
    }
  }

  const exportTaskCsv = (task: any) => {
    const rows = parseResultRows(task)
    if (!rows.length) return
    const header = ['国家,包名,SKU_ID,商品名称,价格,币种,可购,来源或错误']
    const lines = rows.map((r) =>
      [
        r.country_code,
        r.package_name,
        r.sku_id,
        r.title || '',
        r.price ?? '',
        r.currency_code || '',
        r.purchasable,
        r.error || r.source
      ]
        .map((v) => `"${String(v ?? '').replace(/"/g, '""')}"`)
        .join(',')
    )
    const blob = new Blob(['\uFEFF' + header.concat(lines).join('\n')], {
      type: 'text/csv;charset=utf-8;'
    })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `batch_task_${task.id}.csv`
    a.click()
    URL.revokeObjectURL(url)
  }

  return (
    <div className="space-y-4">
      <div className="card">
        <div className="card-header">
          <h2 className="text-sm font-semibold text-slate-900">批量查价任务</h2>
        </div>
        <div className="space-y-3 p-4">
          <div>
            <label className="mb-1 block text-xs font-medium text-slate-700">任务名称</label>
            <input
              className="input max-w-md"
              value={taskName}
              onChange={(e) => setTaskName(e.target.value)}
              placeholder="例如：每周竞品礼包批量巡检"
            />
          </div>
          <div>
            <label className="mb-1 block text-xs font-medium text-slate-700">
              批量明细（每行：包名,SKU_ID,类型,国家）
            </label>
            <textarea
              className="input font-mono text-xs"
              rows={5}
              value={rawLines}
              onChange={(e) => setRawLines(e.target.value)}
              placeholder={'com.example.game,pack_1,INAPP,US\ncom.example.game,pack_1,INAPP,JP'}
            />
          </div>
          <div className="flex gap-2">
            <button onClick={submitBatch} className="btn btn-primary">
              提交异步批量任务
            </button>
            <button onClick={loadTasks} className="btn btn-secondary">
              <RefreshCw className="h-3.5 w-3.5" />
              刷新任务列表
            </button>
          </div>
        </div>
      </div>

      <div className="card overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead className="border-b border-slate-200 bg-slate-50 text-slate-600">
              <tr>
                <th className="px-4 py-2.5">ID</th>
                <th className="px-4 py-2.5">任务名称</th>
                <th className="px-4 py-2.5">总数</th>
                <th className="px-4 py-2.5">成功</th>
                <th className="px-4 py-2.5">失败</th>
                <th className="px-4 py-2.5">状态</th>
                <th className="px-4 py-2.5">创建时间</th>
                <th className="px-4 py-2.5">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {tasks.map((t) => (
                <tr key={t.id} className="hover:bg-slate-50">
                  <td className="px-4 py-2.5">{t.id}</td>
                  <td className="px-4 py-2.5 font-medium text-slate-900">{t.taskName}</td>
                  <td className="px-4 py-2.5">{t.totalCount}</td>
                  <td className="px-4 py-2.5 text-emerald-600 font-semibold">{t.successCount}</td>
                  <td className="px-4 py-2.5 text-red-600 font-semibold">{t.failCount}</td>
                  <td className="px-4 py-2.5">
                    <span
                      className={`badge ${
                        t.status === 'DONE'
                          ? 'bg-emerald-100 text-emerald-700'
                          : t.status === 'RUNNING'
                            ? 'bg-blue-100 text-blue-700'
                            : 'bg-slate-100 text-slate-700'
                      }`}
                    >
                      {t.status}
                    </span>
                  </td>
                  <td className="px-4 py-2.5 text-slate-500">
                    {t.createdAt ? String(t.createdAt).replace('T', ' ').slice(0, 19) : '-'}
                  </td>
                  <td className="px-4 py-2.5">
                    <div className="flex gap-1.5">
                      {t.resultJson && (
                        <>
                          <button onClick={() => setDetailTask(t)} className="btn btn-secondary btn-sm">
                            明细
                          </button>
                          <button onClick={() => exportTaskCsv(t)} className="btn btn-secondary btn-sm">
                            <Download className="h-3 w-3" />
                            CSV
                          </button>
                        </>
                      )}
                    </div>
                  </td>
                </tr>
              ))}
              {!tasks.length && (
                <tr>
                  <td colSpan={8} className="py-8 text-center text-slate-400">
                    暂无批量任务
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </div>

      <Modal
        open={Boolean(detailTask)}
        title={`任务明细 - ${detailTask?.taskName || ''}`}
        onClose={() => setDetailTask(null)}
        maxWidth="max-w-3xl"
      >
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead className="border-b bg-slate-50">
              <tr>
                <th className="px-3 py-2">国家</th>
                <th className="px-3 py-2">包名</th>
                <th className="px-3 py-2">SKU ID</th>
                <th className="px-3 py-2">价格</th>
                <th className="px-3 py-2">币种</th>
                <th className="px-3 py-2">状态</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {parseResultRows(detailTask).map((r, idx) => (
                <tr key={idx}>
                  <td className="px-3 py-2">{r.country_code}</td>
                  <td className="px-3 py-2">{r.package_name}</td>
                  <td className="px-3 py-2 font-mono">{r.sku_id}</td>
                  <td className="px-3 py-2 font-semibold">{r.price ?? '-'}</td>
                  <td className="px-3 py-2">{r.currency_code || '-'}</td>
                  <td className="px-3 py-2">{r.error || r.source}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Modal>
    </div>
  )
}
