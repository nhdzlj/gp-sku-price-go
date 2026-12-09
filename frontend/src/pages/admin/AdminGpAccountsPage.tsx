import { useEffect, useMemo, useState } from 'react'
import { RefreshCw, Upload, Plus } from 'lucide-react'
import http from '@/api/http'
import { Modal } from '@/components/Modal'
import { useToast } from '@/context/ToastContext'
import { getCountryLabel, getCountryMeta } from '@/utils/countries'

const EMPTY_FORM = {
  countryCode: 'US',
  label: '',
  email: '',
  gsfId: '',
  authToken: '',
  aasToken: '',
  acceptLanguage: 'en-US',
  proxy: ''
}

export function AdminGpAccountsPage() {
  const toast = useToast()
  const [accounts, setAccounts] = useState<any[]>([])
  const [countryFilter, setCountryFilter] = useState('')
  const [openModal, setOpenModal] = useState(false)
  const [editingId, setEditingId] = useState<string | null>(null)
  const [openBatch, setOpenBatch] = useState(false)
  const [batchJson, setBatchJson] = useState('')
  const [form, setForm] = useState({ ...EMPTY_FORM })

  const load = async () => {
    const { data } = await http.get('/admin/gp-accounts')
    setAccounts(data || [])
  }

  useEffect(() => {
    load()
  }, [])

  const filtered = useMemo(() => {
    const kw = countryFilter.trim().toLowerCase()
    if (!kw) return accounts
    return accounts.filter((a) => {
      const code = String(a.countryCode || '')
      const zh = getCountryMeta(code).zh
      return (
        code.toLowerCase().includes(kw) ||
        zh.toLowerCase().includes(kw) ||
        String(a.email || '').toLowerCase().includes(kw) ||
        String(a.label || '').toLowerCase().includes(kw)
      )
    })
  }, [accounts, countryFilter])

  const openCreate = () => {
    setEditingId(null)
    setForm({ ...EMPTY_FORM })
    setOpenModal(true)
  }

  const openEdit = (row: any) => {
    setEditingId(String(row.id))
    setForm({
      countryCode: row.countryCode || 'US',
      label: row.label || '',
      email: row.email || '',
      gsfId: row.gsfId || '',
      authToken: '',
      aasToken: '',
      acceptLanguage: row.acceptLanguage || 'en-US',
      proxy: row.proxy || ''
    })
    setOpenModal(true)
  }

  const saveAccount = async () => {
    try {
      if (editingId) {
        const payload: Record<string, any> = {
          countryCode: form.countryCode.trim().toUpperCase(),
          label: form.label.trim(),
          email: form.email.trim(),
          gsfId: form.gsfId.trim(),
          acceptLanguage: form.acceptLanguage.trim() || 'en-US',
          proxy: form.proxy.trim()
        }
        if (form.authToken.trim()) payload.authToken = form.authToken.trim()
        if (form.aasToken.trim()) payload.aasToken = form.aasToken.trim()
        await http.patch(`/admin/gp-accounts/${editingId}`, payload)
        toast.success('账号信息已更新')
      } else {
        await http.post('/admin/gp-accounts', form)
        toast.success('已添加并同步至号码池')
      }
      setOpenModal(false)
      setEditingId(null)
      setForm({ ...EMPTY_FORM })
      load()
    } catch (e: any) {
      toast.error(e.response?.data?.error || '保存失败')
    }
  }

  const batchImport = async () => {
    try {
      const parsed = JSON.parse(batchJson)
      const list = Array.isArray(parsed) ? parsed : parsed.accounts
      const { data } = await http.post('/admin/gp-accounts/batch', { accounts: list })
      toast.success(`批量导入成功：${data.added} 个账号`)
      setOpenBatch(false)
      setBatchJson('')
      load()
    } catch (e: any) {
      toast.error(e.response?.data?.error || e.message || 'JSON 格式错误')
    }
  }

  const checkin = async (id: string) => {
    try {
      await http.post(`/admin/gp-accounts/${id}/checkin`)
      toast.success('GSF ID 已生成')
      load()
    } catch (e: any) {
      toast.error(e.response?.data?.error || 'Checkin 失败')
    }
  }

  const toggle = async (row: any) => {
    await http.patch(`/admin/gp-accounts/${row.id}`, { enabled: row.enabled === 1 ? 0 : 1 })
    load()
  }

  const remove = async (id: string) => {
    await http.delete(`/admin/gp-accounts/${id}`)
    load()
  }

  const previewCountryName = form.countryCode.trim()
    ? getCountryMeta(form.countryCode.trim()).zh
    : '未填写'

  return (
    <div className="card overflow-hidden">
      <div className="card-header flex-wrap gap-2">
        <div>
          <h2 className="text-sm font-semibold text-slate-900">Google 号码池管理（实时采集池同源）</h2>
          <p className="text-xs text-slate-500">
            共 {accounts.length} 个账号 ｜ 生效中：{accounts.filter((a) => a.ready).length} 个
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <input
            className="input input-sm w-44"
            value={countryFilter}
            onChange={(e) => setCountryFilter(e.target.value)}
            placeholder="按国家/邮箱/备注筛选"
          />
          <button onClick={load} className="btn btn-secondary btn-sm">
            <RefreshCw className="h-3.5 w-3.5" />
            刷新
          </button>
          <button onClick={() => setOpenBatch(true)} className="btn btn-secondary btn-sm">
            <Upload className="h-3.5 w-3.5" />
            批量导入
          </button>
          <button onClick={openCreate} className="btn btn-primary btn-sm">
            <Plus className="h-3.5 w-3.5" />
            添加 Google 账号
          </button>
        </div>
      </div>

      <div className="overflow-x-auto">
        <table className="w-full text-left text-xs">
          <thead className="border-b border-slate-200 bg-slate-50 text-slate-600">
            <tr>
              <th className="px-3 py-2.5">ID</th>
              <th className="px-3 py-2.5">国家</th>
              <th className="px-3 py-2.5">备注</th>
              <th className="px-3 py-2.5">邮箱</th>
              <th className="px-3 py-2.5">GSF ID</th>
              <th className="px-3 py-2.5">Token</th>
              <th className="px-3 py-2.5">代理</th>
              <th className="px-3 py-2.5">状态</th>
              <th className="px-3 py-2.5">失败/异常</th>
              <th className="px-3 py-2.5">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {filtered.map((row) => (
              <tr key={row.id} className="hover:bg-slate-50">
                <td className="px-3 py-2 font-mono">{row.id}</td>
                <td className="px-3 py-2 font-semibold">{getCountryLabel(row.countryCode)}</td>
                <td className="px-3 py-2">{row.label || '-'}</td>
                <td className="px-3 py-2">{row.email || '-'}</td>
                <td className="px-3 py-2 font-mono">{row.gsfId || '待生成'}</td>
                <td className="px-3 py-2">
                  {row.hasAasToken ? 'AAS就绪' : row.hasAuthToken ? 'Auth就绪' : '缺失'}
                </td>
                <td className="px-3 py-2">{row.proxy || '-'}</td>
                <td className="px-3 py-2">
                  <span
                    className={`badge ${
                      row.ready
                        ? 'bg-emerald-100 text-emerald-700'
                        : row.enabled === 1
                          ? 'bg-amber-100 text-amber-700'
                          : 'bg-slate-100 text-slate-600'
                    }`}
                  >
                    {row.ready ? '生效中' : row.enabled === 1 ? '缺凭证' : '已禁用'}
                  </span>
                </td>
                <td className="px-3 py-2 max-w-[200px] truncate">
                  {row.failCount > 0 || row.lastError ? (
                    <span className="text-red-600">
                      ({row.failCount}次) {row.lastError}
                    </span>
                  ) : (
                    <span className="text-emerald-600">正常</span>
                  )}
                </td>
                <td className="px-3 py-2">
                  <div className="flex gap-1">
                    <button onClick={() => openEdit(row)} className="btn btn-secondary btn-sm">
                      编辑
                    </button>
                    <button onClick={() => checkin(row.id)} className="btn btn-secondary btn-sm">
                      生成GSF
                    </button>
                    <button onClick={() => toggle(row)} className="btn btn-secondary btn-sm">
                      {row.enabled === 1 ? '禁用' : '启用'}
                    </button>
                    <button onClick={() => remove(row.id)} className="btn btn-danger-outline btn-sm">
                      删除
                    </button>
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <Modal
        open={openModal}
        title={editingId ? '编辑 Google 账号' : '添加 Google 账号到号码池'}
        onClose={() => setOpenModal(false)}
        footer={
          <div className="ml-auto flex gap-2">
            <button onClick={() => setOpenModal(false)} className="btn btn-secondary">
              取消
            </button>
            <button onClick={saveAccount} className="btn btn-primary">
              保存
            </button>
          </div>
        }
      >
        <div className="space-y-2.5 text-xs">
          <div>
            <label className="mb-1 block font-medium text-slate-700">国家代码</label>
            <input
              className="input"
              value={form.countryCode}
              onChange={(e) => setForm({ ...form, countryCode: e.target.value })}
              placeholder="标准2位代码，如 US / JP / DZ / TZ / BO"
            />
            <p className="mt-1 text-[11px] text-slate-500">
              识别国家：<strong>{previewCountryName}</strong>（建议使用 ISO 2 位代码，如阿尔及利亚填 DZ、坦桑尼亚填 TZ）
            </p>
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">备注</label>
            <input className="input" value={form.label} onChange={(e) => setForm({ ...form, label: e.target.value })} />
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">邮箱</label>
            <input className="input" value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} />
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">GSF ID（选填，留空自动申请）</label>
            <input className="input" value={form.gsfId} onChange={(e) => setForm({ ...form, gsfId: e.target.value })} />
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">Auth Token</label>
            <input
              className="input"
              value={form.authToken}
              onChange={(e) => setForm({ ...form, authToken: e.target.value })}
              placeholder={editingId ? '留空保持原 Token 不变' : ''}
            />
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">AAS Token</label>
            <input
              className="input"
              value={form.aasToken}
              onChange={(e) => setForm({ ...form, aasToken: e.target.value })}
              placeholder={editingId ? '留空保持原 AAS Token 不变' : 'aas_et/...'}
            />
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">语言头</label>
            <input className="input" value={form.acceptLanguage} onChange={(e) => setForm({ ...form, acceptLanguage: e.target.value })} />
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">代理地址（可选，留空走全局 Clash）</label>
            <input className="input" value={form.proxy} onChange={(e) => setForm({ ...form, proxy: e.target.value })} placeholder="http://host.docker.internal:7890" />
          </div>
        </div>
      </Modal>

      <Modal
        open={openBatch}
        title="批量导入 Google 账号 JSON"
        onClose={() => setOpenBatch(false)}
        footer={
          <div className="ml-auto flex gap-2">
            <button onClick={() => setOpenBatch(false)} className="btn btn-secondary">
              取消
            </button>
            <button onClick={batchImport} className="btn btn-primary">
              确认导入
            </button>
          </div>
        }
      >
        <textarea
          className="input font-mono text-xs"
          rows={8}
          value={batchJson}
          onChange={(e) => setBatchJson(e.target.value)}
          placeholder='[{"country_code":"US","email":"a@gmail.com","aas_token":"aas_et/..."}]'
        />
      </Modal>
    </div>
  )
}
