import { useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { ChevronDown, ChevronRight, Download, RefreshCw, AlertTriangle, ArrowUpDown } from 'lucide-react'
import http from '@/api/http'
import { Modal } from '@/components/Modal'
import { useAuth } from '@/context/AuthContext'
import { useToast } from '@/context/ToastContext'
import { getCountryMeta } from '@/utils/countries'

interface SavedSku {
  id: number
  packageName: string
  skuId: string
  productType: string
  skuName?: string
  appTitle?: string
  gameId?: number | null
}

interface GameItem {
  id: number
  gameName: string
  packageName?: string
  sortOrder?: number
}

interface GameGroup {
  id: number
  gameName: string
  packageName?: string
  items: SavedSku[]
}

interface PoolCountry {
  countryCode: string
  enabledCount: number
  totalCount: number
}

function isRegionUnavailable(row: any): boolean {
  if (!row || row.purchasable) return false
  return row.source === 'region_unavailable' || /未在此国家|未上架/.test(String(row.error || ''))
}

function formatErrorText(raw: any): string {
  const s = String(raw || '').trim()
  if (!s) return '查询失败'
  const mNoAcc = s.match(/Country \[([A-Za-z0-9_-]+)\] has no configured\/ready Google account in pool/i)
  if (mNoAcc) {
    return `号码池中暂无 [${mNoAcc[1].toUpperCase()}] 国家的可用 Google 账号（未配置或已禁用/熔断）`
  }
  if (/SKU not returned by Google Play/i.test(s)) {
    return 'Google Play 未返回该 SKU（请核对 SKU ID 是否正确，或该商品在当前国家未上架）'
  }
  if (/All candidate accounts failed/i.test(s)) return '该国家所有候选 Google 账号均请求失败'
  if (/Billing Unavailable/i.test(s) && !/计费不可用/.test(s)) {
    return 'Google Play 计费不可用（请检查该账号地区或风控状态）'
  }
  if (/timeout of \d+ms exceeded/i.test(s)) return '查询请求超时，请减少单次勾选数量或稍后重试'
  if (/^Network Error$/i.test(s)) return '网络连接异常，请稍后重试'
  if (/^account_missing$/i.test(s)) return '号码池缺少该国可用账号'
  if (/^fdfe_error$/i.test(s)) return 'Google Play 接口请求失败'
  if (/^worker_unreachable$/i.test(s)) return '采集节点暂不可用'
  if (/^query_error$/i.test(s)) return '查询请求异常'
  return s
}

function formatLocalPrice(row: any): string {
  if (row?.price !== null && row?.price !== undefined && row?.price !== '') {
    const num = Number(row.price)
    if (!Number.isNaN(num)) {
      const formattedNum = Number.isInteger(num) ? String(num) : num.toFixed(2)
      return row.currency_code ? `${formattedNum} ${row.currency_code}` : formattedNum
    }
  }
  return row?.formatted_price || '-'
}

export function QueryPage() {
  const [searchParams] = useSearchParams()
  const { hasPerm, fetchMe } = useAuth()
  const toast = useToast()

  const [loading, setLoading] = useState(false)
  const [catalogLoading, setCatalogLoading] = useState(false)
  const [countriesLoading, setCountriesLoading] = useState(false)

  const [rows, setRows] = useState<any[]>([])
  const [appMeta, setAppMeta] = useState<any>(null)
  const [resultViewMode, setResultViewMode] = useState<'matrix' | 'list'>('matrix')
  const [matrixSortKey, setMatrixSortKey] = useState<string>('')
  const [matrixSortAsc, setMatrixSortAsc] = useState<boolean>(true)
  const [showAlert, setShowAlert] = useState(true)

  const [gameList, setGameList] = useState<GameItem[]>([])
  const [collapsedGameIds, setCollapsedGameIds] = useState<number[]>([])
  const [catalogList, setCatalogList] = useState<SavedSku[]>([])
  const [selectedCatalogIds, setSelectedCatalogIds] = useState<number[]>([])
  const [skuSearch, setSkuSearch] = useState('')

  const [availableCountries, setAvailableCountries] = useState<PoolCountry[]>([])
  const [selectedCountries, setSelectedCountries] = useState<string[]>([])
  const [countryMode, setCountryMode] = useState<'multi' | 'single'>('multi')
  const [countrySearch, setCountrySearch] = useState('')

  const [packageName, setPackageName] = useState(() => searchParams.get('pkg') || '')
  const [skuIdsText, setSkuIdsText] = useState(() => searchParams.get('sku') || '')
  const [productType, setProductType] = useState(() => searchParams.get('type') || 'INAPP')
  const [forceRefresh, setForceRefresh] = useState(false)

  const [editModal, setEditModal] = useState<{
    visible: boolean
    saving: boolean
    id: number | null
    gameId: number | null
    packageName: string
    skuId: string
    productType: string
    skuName: string
  }>({
    visible: false,
    saving: false,
    id: null,
    gameId: null,
    packageName: '',
    skuId: '',
    productType: 'INAPP',
    skuName: ''
  })

  const [gameModal, setGameModal] = useState<{
    visible: boolean
    saving: boolean
    id: number | null
    gameName: string
    packageName: string
  }>({
    visible: false,
    saving: false,
    id: null,
    gameName: '',
    packageName: ''
  })

  const loadCatalog = async () => {
    setCatalogLoading(true)
    try {
      const [catResp, gameResp] = await Promise.all([http.get('/catalog'), http.get('/games')])
      setCatalogList(catResp.data || [])
      setGameList(gameResp.data || [])
    } catch (e: any) {
      toast.error(e.response?.data?.error || '加载已保存 SKU 失败')
    } finally {
      setCatalogLoading(false)
    }
  }

  const loadAvailableCountries = async () => {
    setCountriesLoading(true)
    try {
      const { data } = await http.get<PoolCountry[]>('/available-countries')
      const list = data || []
      setAvailableCountries(list)
      const validSet = new Set(list.map((c) => c.countryCode))
      setSelectedCountries((prev) => {
        const filtered = prev.filter((c) => validSet.has(c))
        if (!filtered.length && list.length) return [list[0].countryCode]
        return filtered
      })
    } catch (e: any) {
      toast.error(e.response?.data?.error || '加载号码池国家失败')
    } finally {
      setCountriesLoading(false)
    }
  }

  useEffect(() => {
    loadCatalog()
    loadAvailableCountries()
  }, [])

  const selectedEditGamePkg = useMemo(() => {
    if (!editModal.gameId) return ''
    return (gameList.find((g) => g.id === editModal.gameId)?.packageName || '').trim()
  }, [editModal.gameId, gameList])

  const filteredCatalog = useMemo(() => {
    const kw = skuSearch.trim().toLowerCase()
    if (!kw) return catalogList
    const gameNameMap = new Map(gameList.map((g) => [g.id, g.gameName.toLowerCase()]))
    return catalogList.filter((item) => {
      const gName = item.gameId ? gameNameMap.get(item.gameId) || '' : ''
      return (
        (item.skuName || '').toLowerCase().includes(kw) ||
        item.skuId.toLowerCase().includes(kw) ||
        item.packageName.toLowerCase().includes(kw) ||
        gName.includes(kw)
      )
    })
  }, [catalogList, gameList, skuSearch])

  const groupedCatalog = useMemo<GameGroup[]>(() => {
    const kw = skuSearch.trim().toLowerCase()
    const groups: GameGroup[] = []
    const byGame = new Map<number, SavedSku[]>()
    const ungrouped: SavedSku[] = []

    for (const item of filteredCatalog) {
      if (item.gameId && gameList.some((g) => g.id === item.gameId)) {
        if (!byGame.has(item.gameId)) byGame.set(item.gameId, [])
        byGame.get(item.gameId)!.push(item)
      } else {
        ungrouped.push(item)
      }
    }

    for (const g of gameList) {
      const items = byGame.get(g.id) || []
      if (!kw || items.length > 0 || g.gameName.toLowerCase().includes(kw)) {
        groups.push({ id: g.id, gameName: g.gameName, packageName: g.packageName || '', items })
      }
    }
    if (ungrouped.length > 0) {
      groups.push({ id: 0, gameName: '未分组', items: ungrouped })
    }
    return groups
  }, [filteredCatalog, gameList, skuSearch])

  const filteredCountries = useMemo(() => {
    const kw = countrySearch.trim().toLowerCase()
    if (!kw) return availableCountries
    return availableCountries.filter((c) => {
      const meta = getCountryMeta(c.countryCode)
      return (
        c.countryCode.toLowerCase().includes(kw) ||
        meta.zh.toLowerCase().includes(kw) ||
        meta.currency.toLowerCase().includes(kw)
      )
    })
  }, [availableCountries, countrySearch])

  const totalSelectedSkus = useMemo(() => {
    const manualCount = skuIdsText.split(',').map((s) => s.trim()).filter(Boolean).length
    return selectedCatalogIds.length + manualCount
  }, [selectedCatalogIds.length, skuIdsText])

  const matrixSkus = useMemo(() => {
    const seen = new Map<string, { key: string; label: string }>()
    for (const r of rows) {
      const key = `${r.package_name}|${r.sku_id}`
      if (!seen.has(key)) {
        seen.set(key, { key, label: r.custom_sku_name || r.title || r.sku_id })
      }
    }
    return Array.from(seen.values())
  }, [rows])

  const matrixRows = useMemo(() => {
    const byCountry = new Map<
      string,
      { country_code: string; currency_code: string; cells: Record<string, any>; allFailed: boolean }
    >()
    for (const r of rows) {
      const cc = String(r.country_code || '').toUpperCase()
      if (!byCountry.has(cc)) {
        byCountry.set(cc, {
          country_code: cc,
          currency_code: r.currency_code || getCountryMeta(cc).currency || '',
          cells: {},
          allFailed: true
        })
      }
      const entry = byCountry.get(cc)!
      const skuKey = `${r.package_name}|${r.sku_id}`
      entry.cells[skuKey] = r
      if (r.purchasable) {
        entry.allFailed = false
        if (r.currency_code) entry.currency_code = r.currency_code
      }
    }
    const list = Array.from(byCountry.values())
    const activeKey = matrixSortKey || matrixSkus[0]?.key
    if (activeKey && list.length > 1) {
      list.sort((a, b) => {
        const ca = typeof a.cells?.[activeKey]?.cny_price === 'number' ? a.cells[activeKey].cny_price : null
        const cb = typeof b.cells?.[activeKey]?.cny_price === 'number' ? b.cells[activeKey].cny_price : null
        if (ca === null && cb === null) return 0
        if (ca === null) return 1
        if (cb === null) return -1
        return matrixSortAsc ? ca - cb : cb - ca
      })
    }
    return list
  }, [rows, matrixSkus, matrixSortKey, matrixSortAsc])

  const hasPurchasableRows = useMemo(() => rows.some((r) => Boolean(r.purchasable)), [rows])

  const failedCountrySummaries = useMemo(() => {
    const errMap = new Map<string, string>()
    for (const r of rows) {
      if (!r.purchasable) {
        const cc = String(r.country_code || '').toUpperCase()
        if (!errMap.has(cc)) {
          errMap.set(cc, formatErrorText(r.error || r.source))
        }
      }
    }
    return Array.from(errMap.entries()).map(([countryCode, error]) => ({ countryCode, error }))
  }, [rows])

  const toggleGameCollapse = (id: number) => {
    setCollapsedGameIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]))
  }

  const toggleGroupSelection = (group: GameGroup) => {
    const ids = group.items.map((i) => i.id)
    const allSel = ids.length > 0 && ids.every((id) => selectedCatalogIds.includes(id))
    if (allSel) {
      setSelectedCatalogIds((prev) => prev.filter((id) => !ids.includes(id)))
    } else {
      setSelectedCatalogIds((prev) => Array.from(new Set([...prev, ...ids])))
    }
  }

  const toggleSkuSelection = (id: number) => {
    setSelectedCatalogIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]))
  }

  const toggleCountrySelection = (code: string) => {
    if (countryMode === 'single') {
      setSelectedCountries([code])
      return
    }
    setSelectedCountries((prev) => (prev.includes(code) ? prev.filter((c) => c !== code) : [...prev, code]))
  }

  const onCountryModeChange = (mode: 'multi' | 'single') => {
    setCountryMode(mode)
    if (mode === 'single' && selectedCountries.length > 1) {
      setSelectedCountries([selectedCountries[0]])
    }
  }

  const saveGameModal = async () => {
    if (!gameModal.gameName.trim()) {
      toast.warning('请填写游戏名称')
      return
    }
    setGameModal((p) => ({ ...p, saving: true }))
    try {
      if (gameModal.id) {
        await http.put(`/games/${gameModal.id}`, {
          gameName: gameModal.gameName.trim(),
          packageName: gameModal.packageName.trim()
        })
        toast.success('游戏分组已更新')
      } else {
        await http.post('/games', {
          gameName: gameModal.gameName.trim(),
          packageName: gameModal.packageName.trim()
        })
        toast.success('游戏分组已添加')
      }
      setGameModal((p) => ({ ...p, visible: false }))
      await loadCatalog()
    } catch (e: any) {
      toast.error(e.response?.data?.error || '保存游戏分组失败')
    } finally {
      setGameModal((p) => ({ ...p, saving: false }))
    }
  }

  const deleteGameFromModal = async () => {
    if (!gameModal.id) return
    try {
      await http.delete(`/games/${gameModal.id}`)
      setGameModal((p) => ({ ...p, visible: false }))
      toast.success('游戏分组已删除，其下 SKU 已移至未分组')
      await loadCatalog()
    } catch (e: any) {
      toast.error(e.response?.data?.error || '删除失败')
    }
  }

  const saveSkuModal = async () => {
    if (!editModal.skuId.trim()) {
      toast.warning('请填写 SKU ID')
      return
    }
    setEditModal((p) => ({ ...p, saving: true }))
    try {
      const payload = {
        gameId: editModal.gameId || null,
        packageName: editModal.packageName.trim(),
        skuId: editModal.skuId.trim(),
        productType: editModal.productType,
        skuName: editModal.skuName.trim()
      }
      if (editModal.id) {
        await http.put(`/catalog/${editModal.id}`, payload)
        toast.success('SKU 已更新')
      } else {
        await http.post('/catalog', payload)
        toast.success('SKU 已保存')
      }
      setEditModal((p) => ({ ...p, visible: false }))
      await loadCatalog()
    } catch (e: any) {
      toast.error(e.response?.data?.error || '保存失败')
    } finally {
      setEditModal((p) => ({ ...p, saving: false }))
    }
  }

  const deleteSkuFromModal = async () => {
    if (!editModal.id) return
    try {
      await http.delete(`/catalog/${editModal.id}`)
      setSelectedCatalogIds((prev) => prev.filter((id) => id !== editModal.id))
      setEditModal((p) => ({ ...p, visible: false }))
      toast.success('已删除')
      await loadCatalog()
    } catch (e: any) {
      toast.error(e.response?.data?.error || '删除失败')
    }
  }

  const onQuery = async () => {
    if (!selectedCountries.length) {
      toast.warning('请至少选择一个查询国家')
      return
    }
    const groups = new Map<string, { packageName: string; productType: string; skuIds: Set<string> }>()
    const nameMap = new Map<string, string>()
    const gamePkgMap = new Map<number, string>(gameList.map((g) => [g.id, (g.packageName || '').trim()]))
    const missingPkgSkus: string[] = []

    for (const item of catalogList) {
      const pkg = (item.packageName || '').trim() || (item.gameId ? gamePkgMap.get(item.gameId) || '' : '')
      if (item.skuName) {
        nameMap.set(`${pkg}|${item.skuId}`, item.skuName)
      }
      if (selectedCatalogIds.includes(item.id)) {
        if (!pkg) {
          missingPkgSkus.push(item.skuName || item.skuId)
          continue
        }
        const gk = `${pkg}|${item.productType || 'INAPP'}`
        if (!groups.has(gk)) {
          groups.set(gk, { packageName: pkg, productType: item.productType || 'INAPP', skuIds: new Set() })
        }
        groups.get(gk)!.skuIds.add(item.skuId)
      }
    }

    if (missingPkgSkus.length) {
      toast.warning(`SKU「${missingPkgSkus.join('、')}」尚未填写包名，请先点击「编辑」补全包名后再查询`)
      return
    }

    const manualSkus = skuIdsText.split(',').map((s) => s.trim()).filter(Boolean)
    if (manualSkus.length) {
      const pkg = packageName.trim()
      if (!pkg) {
        toast.warning('手动输入 SKU ID 时，请先在上方填写 Package Name')
        return
      }
      const gk = `${pkg}|${productType}`
      if (!groups.has(gk)) {
        groups.set(gk, { packageName: pkg, productType, skuIds: new Set() })
      }
      manualSkus.forEach((s) => groups.get(gk)!.skuIds.add(s))
    }

    if (!groups.size) {
      toast.warning('请在左侧勾选已保存 SKU，或在上方输入 SKU ID')
      return
    }

    setLoading(true)
    setRows([])
    setAppMeta(null)
    setShowAlert(true)
    setMatrixSortKey('')
    setMatrixSortAsc(true)

    try {
      const merged: any[] = []
      let foundMeta: any = null
      for (const g of groups.values()) {
        try {
          const { data } = await http.post('/query', {
            package_name: g.packageName,
            sku_ids: Array.from(g.skuIds),
            product_type: g.productType,
            countries: selectedCountries,
            force_refresh: forceRefresh
          })
          if (!foundMeta && data.app_meta) foundMeta = data.app_meta
          for (const r of data.results || []) {
            merged.push({ ...r, custom_sku_name: nameMap.get(`${r.package_name}|${r.sku_id}`) || '' })
          }
        } catch (groupErr: any) {
          const errMsg = groupErr.response?.data?.error || groupErr.message || '请求失败'
          for (const cc of selectedCountries) {
            for (const sku of g.skuIds) {
              merged.push({
                package_name: g.packageName,
                sku_id: sku,
                product_type: g.productType,
                country_code: cc,
                purchasable: false,
                price: null,
                cny_price: null,
                source: 'query_error',
                error: errMsg,
                custom_sku_name: nameMap.get(`${g.packageName}|${sku}`) || ''
              })
            }
          }
        }
      }
      if (selectedCountries.length > 1) {
        merged.sort((a, b) => {
          const ca = typeof a.cny_price === 'number' ? a.cny_price : null
          const cb = typeof b.cny_price === 'number' ? b.cny_price : null
          if (ca === null && cb === null) return 0
          if (ca === null) return 1
          if (cb === null) return -1
          return ca - cb
        })
      }
      setAppMeta(foundMeta)
      setRows(merged)
      await Promise.all([fetchMe(), loadCatalog()])
    } catch (e: any) {
      toast.error(e.response?.data?.error || '查询失败')
    } finally {
      setLoading(false)
    }
  }

  const exportCsv = () => {
    const header = ['国家,包名,SKU_ID,中文名或商品名称,当地价格,币种,折合人民币(CNY),可购买,来源或错误']
    const lines = rows.map((r) =>
      [
        r.country_code,
        r.package_name,
        r.sku_id,
        r.custom_sku_name || r.title || '',
        r.price ?? '',
        r.currency_code || '',
        r.cny_price ?? '',
        r.purchasable,
        r.error ? formatErrorText(r.error) : r.source
      ]
        .map((v) => `"${String(v).replace(/"/g, '""')}"`)
        .join(',')
    )
    const blob = new Blob(['\uFEFF' + header.concat(lines).join('\n')], { type: 'text/csv;charset=utf-8;' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `sku_prices_${Date.now()}.csv`
    a.click()
    URL.revokeObjectURL(url)
  }

  return (
    <div className="space-y-3.5">
      {/* 顶部快速输入与操作栏 */}
      <div className="card p-3.5">
        <div className="flex flex-wrap items-center gap-2.5">
          <input
            className="input input-sm w-60"
            value={packageName}
            onChange={(e) => setPackageName(e.target.value)}
            placeholder="Package Name（如 com.gaijingames.wtm）"
          />
          <input
            className="input input-sm w-72"
            value={skuIdsText}
            onChange={(e) => setSkuIdsText(e.target.value)}
            placeholder="手动 SKU ID（逗号分隔，可与左侧勾选叠加）"
          />
          <select
            className="input input-sm w-36"
            value={productType}
            onChange={(e) => setProductType(e.target.value)}
          >
            <option value="INAPP">INAPP（内购）</option>
            <option value="SUBS">SUBS（订阅）</option>
          </select>
          <button
            className="btn btn-secondary btn-sm"
            disabled={!packageName.trim() || !skuIdsText.trim()}
            onClick={() => {
              const firstSku = skuIdsText.split(',').map((s) => s.trim()).filter(Boolean)[0] || ''
              setEditModal({
                visible: true,
                saving: false,
                id: null,
                gameId: null,
                packageName: packageName.trim(),
                skuId: firstSku,
                productType,
                skuName: ''
              })
            }}
          >
            保存当前 SKU
          </button>
          <button className="btn btn-primary btn-sm" disabled={loading} onClick={onQuery}>
            {loading ? '查询中...' : '查询真实售价'}
            {totalSelectedSkus > 0 && selectedCountries.length > 0 && (
              <span className="ml-0.5">
                ({totalSelectedSkus}×{selectedCountries.length})
              </span>
            )}
          </button>
          {hasPerm('sku:query:force') && (
            <label className="flex cursor-pointer items-center gap-1.5 text-xs text-slate-700">
              <input
                type="checkbox"
                checked={forceRefresh}
                onChange={(e) => setForceRefresh(e.target.checked)}
                className="h-3.5 w-3.5 rounded border-slate-300 text-blue-600"
              />
              强制跳过缓存
            </label>
          )}
          {hasPerm('sku:export') && rows.length > 0 && (
            <button onClick={exportCsv} className="btn btn-secondary btn-sm">
              <Download className="h-3.5 w-3.5" />
              导出 CSV
            </button>
          )}
        </div>
      </div>

      {/* 三栏工作台 */}
      <div className="grid grid-cols-1 gap-3.5 lg:grid-cols-12">
        {/* 左栏：已保存 SKU（游戏父级 -> SKU 子级） */}
        <div className="card flex flex-col lg:col-span-4 xl:col-span-3">
          <div className="card-header">
            <strong className="text-xs font-semibold text-slate-900">
              已保存 SKU ({catalogList.length})
            </strong>
            <div className="flex items-center gap-2 text-xs">
              <button
                onClick={() => setGameModal({ visible: true, saving: false, id: null, gameName: '', packageName: '' })}
                className="font-medium text-blue-600 hover:underline"
              >
                + 游戏
              </button>
              <button
                onClick={() =>
                  setEditModal({
                    visible: true,
                    saving: false,
                    id: null,
                    gameId: null,
                    packageName: packageName.trim(),
                    skuId: '',
                    productType,
                    skuName: ''
                  })
                }
                className="font-medium text-blue-600 hover:underline"
              >
                + SKU
              </button>
              <button
                onClick={() => setSelectedCatalogIds(filteredCatalog.map((i) => i.id))}
                className="text-slate-600 hover:underline"
              >
                全选
              </button>
              <button onClick={() => setSelectedCatalogIds([])} className="text-slate-500 hover:underline">
                清空
              </button>
            </div>
          </div>

          <div className="p-3">
            <input
              className="input input-sm mb-2.5"
              value={skuSearch}
              onChange={(e) => setSkuSearch(e.target.value)}
              placeholder="搜索游戏 / 中文名 / SKU ID / 包名"
            />
            <div className="max-h-[540px] space-y-2 overflow-y-auto pr-1">
              {catalogLoading && <div className="py-6 text-center text-xs text-slate-400">加载中...</div>}
              {!catalogLoading && !groupedCatalog.length && (
                <div className="py-10 text-center text-xs text-slate-400">
                  暂无游戏或 SKU，点击上方「+ 游戏」或「+ SKU」添加
                </div>
              )}
              {groupedCatalog.map((group) => {
                const collapsed = collapsedGameIds.includes(group.id)
                const allSel =
                  group.items.length > 0 && group.items.every((i) => selectedCatalogIds.includes(i.id))
                const someSel =
                  !allSel && group.items.some((i) => selectedCatalogIds.includes(i.id))
                return (
                  <div key={group.id} className="overflow-hidden rounded-lg border border-slate-200 bg-white">
                    <div
                      onClick={() => toggleGameCollapse(group.id)}
                      className="flex cursor-pointer select-none items-center gap-1.5 border-b border-slate-100 bg-slate-50 px-2.5 py-2 hover:bg-slate-100"
                    >
                      {collapsed ? (
                        <ChevronRight className="h-3.5 w-3.5 shrink-0 text-slate-500" />
                      ) : (
                        <ChevronDown className="h-3.5 w-3.5 shrink-0 text-slate-500" />
                      )}
                      {group.items.length > 0 && (
                        <input
                          type="checkbox"
                          checked={allSel}
                          ref={(el) => {
                            if (el) el.indeterminate = someSel
                          }}
                          onClick={(e) => e.stopPropagation()}
                          onChange={() => toggleGroupSelection(group)}
                          className="h-3.5 w-3.5 rounded border-slate-300 text-blue-600"
                        />
                      )}
                      <span className="truncate text-xs font-bold text-slate-900">{group.gameName}</span>
                      <span className="flex-1 text-[11px] text-slate-500">({group.items.length})</span>
                      {group.id > 0 && (
                        <div className="flex items-center gap-2 text-[11px]" onClick={(e) => e.stopPropagation()}>
                          <button
                            onClick={() =>
                              setEditModal({
                                visible: true,
                                saving: false,
                                id: null,
                                gameId: group.id,
                                packageName: packageName.trim(),
                                skuId: '',
                                productType,
                                skuName: ''
                              })
                            }
                            className="font-medium text-blue-600 hover:underline"
                          >
                            +SKU
                          </button>
                          <button
                            onClick={() =>
                              setGameModal({
                                visible: true,
                                saving: false,
                                id: group.id,
                                gameName: group.gameName,
                                packageName: group.packageName || ''
                              })
                            }
                            className="text-slate-600 hover:underline"
                          >
                            改名
                          </button>
                        </div>
                      )}
                    </div>
                    {!collapsed && (
                      <div className="space-y-1.5 p-1.5">
                        {!group.items.length && (
                          <div className="px-2 py-1.5 text-[11px] text-slate-400">
                            暂无子 SKU，点击右侧「+SKU」添加
                          </div>
                        )}
                        {group.items.map((item) => {
                          const selected = selectedCatalogIds.includes(item.id)
                          return (
                            <div
                              key={item.id}
                              onClick={() => toggleSkuSelection(item.id)}
                              className={`ml-1.5 flex cursor-pointer items-center gap-2 rounded-md border px-2.5 py-2 transition ${
                                selected
                                  ? 'border-blue-500 bg-blue-50/70'
                                  : 'border-slate-200 hover:border-blue-300 hover:bg-slate-50'
                              }`}
                            >
                              <input
                                type="checkbox"
                                checked={selected}
                                onClick={(e) => e.stopPropagation()}
                                onChange={() => toggleSkuSelection(item.id)}
                                className="h-3.5 w-3.5 shrink-0 rounded border-slate-300 text-blue-600"
                              />
                              <div className="min-w-0 flex-1">
                                <div className="flex items-center gap-1.5">
                                  <span className="truncate text-xs font-semibold text-slate-900">
                                    {item.skuName || item.skuId}
                                  </span>
                                  <span className="badge shrink-0 bg-slate-100 px-1.5 py-0 text-[10px] text-slate-600">
                                    {item.productType}
                                  </span>
                                </div>
                                <div className="truncate text-[11px] text-slate-500">
                                  {item.packageName} · {item.skuId}
                                </div>
                              </div>
                              <button
                                onClick={(e) => {
                                  e.stopPropagation()
                                  setEditModal({
                                    visible: true,
                                    saving: false,
                                    id: item.id,
                                    gameId: item.gameId ?? null,
                                    packageName: item.packageName,
                                    skuId: item.skuId,
                                    productType: item.productType || 'INAPP',
                                    skuName: item.skuName || ''
                                  })
                                }}
                                className="shrink-0 text-[11px] font-medium text-blue-600 hover:underline"
                              >
                                编辑
                              </button>
                            </div>
                          )
                        })}
                      </div>
                    )}
                  </div>
                )
              })}
            </div>
          </div>
        </div>

        {/* 中栏：选择国家 */}
        <div className="card flex flex-col lg:col-span-3">
          <div className="card-header">
            <strong className="text-xs font-semibold text-slate-900">
              选择国家 ({selectedCountries.length}/{availableCountries.length})
            </strong>
            <div className="inline-flex overflow-hidden rounded-md border border-slate-300 text-[11px]">
              <button
                onClick={() => onCountryModeChange('multi')}
                className={`px-2 py-0.5 ${countryMode === 'multi' ? 'bg-blue-600 text-white' : 'bg-white text-slate-700'}`}
              >
                多选
              </button>
              <button
                onClick={() => onCountryModeChange('single')}
                className={`px-2 py-0.5 ${countryMode === 'single' ? 'bg-blue-600 text-white' : 'bg-white text-slate-700'}`}
              >
                单选
              </button>
            </div>
          </div>
          <div className="p-3">
            <div className="mb-2.5 flex items-center gap-1.5">
              <input
                className="input input-sm flex-1"
                value={countrySearch}
                onChange={(e) => setCountrySearch(e.target.value)}
                placeholder="搜索国家 (名称/代码)"
              />
              {countryMode === 'multi' && (
                <button
                  onClick={() => setSelectedCountries(filteredCountries.map((c) => c.countryCode))}
                  className="shrink-0 text-xs text-slate-600 hover:underline"
                >
                  全选
                </button>
              )}
              <button onClick={() => setSelectedCountries([])} className="shrink-0 text-xs text-slate-500 hover:underline">
                清空
              </button>
              <button onClick={loadAvailableCountries} className="shrink-0 text-xs text-blue-600 hover:underline" title="刷新">
                <RefreshCw className={`h-3.5 w-3.5 ${countriesLoading ? 'animate-spin' : ''}`} />
              </button>
            </div>
            <div className="max-h-[540px] space-y-1.5 overflow-y-auto pr-1">
              {!filteredCountries.length && (
                <div className="py-10 text-center text-xs text-slate-400">Google 号码池暂无可用国家账号</div>
              )}
              {filteredCountries.map((c) => {
                const selected = selectedCountries.includes(c.countryCode)
                const meta = getCountryMeta(c.countryCode)
                return (
                  <div
                    key={c.countryCode}
                    onClick={() => toggleCountrySelection(c.countryCode)}
                    className={`flex cursor-pointer items-center gap-2 rounded-md border px-2.5 py-2 text-xs transition ${
                      selected
                        ? 'border-blue-500 bg-blue-50/70'
                        : 'border-slate-200 hover:border-blue-300 hover:bg-slate-50'
                    }`}
                  >
                    <input
                      type={countryMode === 'multi' ? 'checkbox' : 'radio'}
                      checked={selected}
                      onChange={() => {}}
                      className="h-3.5 w-3.5 shrink-0 border-slate-300 text-blue-600"
                    />
                    <div className="min-w-0 flex-1">
                      <span className="font-medium text-slate-900">{meta.zh}</span>
                      <span className="ml-1 text-slate-500">({c.countryCode})</span>
                    </div>
                    <span className="badge bg-emerald-100 text-emerald-700">{c.enabledCount} 账号</span>
                  </div>
                )
              })}
            </div>
          </div>
        </div>

        {/* 右栏：查询结果 */}
        <div className="card flex flex-col lg:col-span-5 xl:col-span-6">
          <div className="card-header flex-wrap gap-2">
            <div className="flex items-center gap-2.5">
              <strong className="text-xs font-semibold text-slate-900">查询结果 ({rows.length})</strong>
              {matrixSkus.length > 1 && (
                <div className="inline-flex overflow-hidden rounded-md border border-slate-300 text-[11px]">
                  <button
                    onClick={() => setResultViewMode('matrix')}
                    className={`px-2 py-0.5 ${resultViewMode === 'matrix' ? 'bg-blue-600 text-white' : 'bg-white text-slate-700'}`}
                  >
                    矩阵对比
                  </button>
                  <button
                    onClick={() => setResultViewMode('list')}
                    className={`px-2 py-0.5 ${resultViewMode === 'list' ? 'bg-blue-600 text-white' : 'bg-white text-slate-700'}`}
                  >
                    明细列表
                  </button>
                </div>
              )}
            </div>
            {appMeta && (
              <span className="truncate text-xs text-slate-500">
                {appMeta.app_title || '-'} ｜ {appMeta.developer || '-'}
              </span>
            )}
          </div>

          <div className="p-3">
            {showAlert && failedCountrySummaries.length > 0 && (
              <div className="mb-3 rounded-lg border border-amber-200 bg-amber-50 p-3 text-xs text-amber-900">
                <div className="flex items-center justify-between font-semibold">
                  <span className="flex items-center gap-1.5">
                    <AlertTriangle className="h-4 w-4 text-amber-600" />
                    {hasPurchasableRows
                      ? '以下国家查询失败（其他国家已正常返回）：'
                      : '查询未返回有效价格：'}
                  </span>
                  <button onClick={() => setShowAlert(false)} className="text-amber-700 hover:underline">
                    收起
                  </button>
                </div>
                <div className="mt-1 space-y-0.5 leading-relaxed">
                  {failedCountrySummaries.map((f) => (
                    <div key={f.countryCode}>
                      <strong>
                        {getCountryMeta(f.countryCode).zh} ({f.countryCode})
                      </strong>
                      ：{f.error}
                    </div>
                  ))}
                </div>
              </div>
            )}

            {!rows.length ? (
              <div className="py-16 text-center text-xs text-slate-400">
                在左侧勾选或输入 SKU，选择国家后点击「查询真实售价」
              </div>
            ) : matrixSkus.length > 1 && resultViewMode === 'matrix' ? (
              <div className="max-h-[560px] overflow-auto rounded-lg border border-slate-200">
                <table className="w-full border-collapse text-xs">
                  <thead className="sticky top-0 z-10 bg-slate-50 text-slate-700">
                    <tr>
                      <th className="border-b border-r border-slate-200 px-3 py-2 text-left min-w-[130px]">
                        国家/地区
                      </th>
                      {matrixSkus.map((sku) => (
                        <th
                          key={sku.key}
                          onClick={() => {
                            if (matrixSortKey === sku.key) setMatrixSortAsc(!matrixSortAsc)
                            else {
                              setMatrixSortKey(sku.key)
                              setMatrixSortAsc(true)
                            }
                          }}
                          className="cursor-pointer border-b border-r border-slate-200 px-3 py-2 text-center min-w-[120px] hover:bg-slate-100"
                        >
                          <div className="flex items-center justify-center gap-1 font-semibold">
                            <span>{sku.label}</span>
                            <ArrowUpDown className="h-3 w-3 text-slate-400" />
                          </div>
                          <div className="text-[10px] font-normal text-slate-500">当地 / CNY</div>
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {matrixRows.map((row) => (
                      <tr key={row.country_code} className="hover:bg-slate-50">
                        <td className="border-r border-slate-200 px-3 py-2">
                          <div className="flex items-center gap-1.5">
                            <span className="font-semibold text-slate-900">
                              {getCountryMeta(row.country_code).zh}
                            </span>
                            {row.allFailed && (
                              <span className="badge bg-red-100 text-red-700">未上架</span>
                            )}
                          </div>
                          <div className="text-[11px] text-slate-500">
                            ({row.currency_code || row.country_code})
                          </div>
                        </td>
                        {matrixSkus.map((sku) => {
                          const cell = row.cells[sku.key]
                          return (
                            <td key={sku.key} className="border-r border-slate-100 px-3 py-2 text-center">
                              {cell && cell.purchasable ? (
                                <div>
                                  <div
                                    className="font-bold text-emerald-600"
                                    title={cell.formatted_price ? `Google 原文: ${cell.formatted_price}` : ''}
                                  >
                                    {formatLocalPrice(cell)}
                                  </div>
                                  <div className="text-[11px] text-slate-600">
                                    {cell.cny_price !== null && cell.cny_price !== undefined
                                      ? `¥${Number(cell.cny_price).toFixed(2)}`
                                      : '-'}
                                  </div>
                                </div>
                              ) : cell ? (
                                <span
                                  className={`cursor-help font-semibold ${
                                    isRegionUnavailable(cell) ? 'text-amber-600' : 'text-red-600'
                                  }`}
                                  title={cell.error ? formatErrorText(cell.error) : '未上架'}
                                >
                                  {isRegionUnavailable(cell) ? '未上架' : cell.error ? '不可购' : '未上架'}
                                </span>
                              ) : (
                                <span className="text-slate-400">-</span>
                              )}
                            </td>
                          )
                        })}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : (
              <div className="max-h-[560px] overflow-auto rounded-lg border border-slate-200">
                <table className="w-full text-left text-xs">
                  <thead className="sticky top-0 bg-slate-50 text-slate-600">
                    <tr className="border-b border-slate-200">
                      <th className="px-3 py-2">国家</th>
                      <th className="px-3 py-2">SKU / 中文名</th>
                      <th className="px-3 py-2">当地价格</th>
                      <th className="px-3 py-2">币种</th>
                      <th className="px-3 py-2">折合人民币</th>
                      <th className="px-3 py-2">可购</th>
                      <th className="px-3 py-2">来源/状态</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {rows.map((row, idx) => (
                      <tr key={idx} className="hover:bg-slate-50">
                        <td className="px-3 py-2 whitespace-nowrap">
                          {getCountryMeta(row.country_code).zh} ({row.country_code})
                        </td>
                        <td className="px-3 py-2">
                          <div className="font-semibold text-slate-900">
                            {row.custom_sku_name || row.title || row.sku_id}
                          </div>
                          <div className="text-[11px] text-slate-500">
                            {row.package_name} · {row.sku_id}
                          </div>
                        </td>
                        <td
                          className="px-3 py-2 font-bold text-slate-900 whitespace-nowrap"
                          title={row.formatted_price ? `Google 原文: ${row.formatted_price}` : ''}
                        >
                          {formatLocalPrice(row)}
                        </td>
                        <td className="px-3 py-2">{row.currency_code || '-'}</td>
                        <td className="px-3 py-2 font-semibold text-red-600 whitespace-nowrap">
                          {row.cny_price !== null && row.cny_price !== undefined
                            ? `¥${Number(row.cny_price).toFixed(2)}`
                            : '-'}
                        </td>
                        <td className="px-3 py-2">
                          <span
                            className={`badge ${
                              row.purchasable
                                ? 'bg-emerald-100 text-emerald-700'
                                : isRegionUnavailable(row)
                                  ? 'bg-amber-100 text-amber-700'
                                  : 'bg-red-100 text-red-700'
                            }`}
                          >
                            {row.purchasable ? '是' : isRegionUnavailable(row) ? '未上架' : '否'}
                          </span>
                        </td>
                        <td className="px-3 py-2 text-slate-600">
                          {row.error ? formatErrorText(row.error) : row.source}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        </div>
      </div>

      {/* 新增 / 编辑 SKU 弹窗 */}
      <Modal
        open={editModal.visible}
        title={editModal.id ? '编辑 SKU' : '保存 SKU'}
        onClose={() => setEditModal((p) => ({ ...p, visible: false }))}
        footer={
          <>
            <div>
              {editModal.id && (
                <button onClick={deleteSkuFromModal} className="btn btn-danger-outline btn-sm">
                  删除
                </button>
              )}
            </div>
            <div className="flex gap-2">
              <button onClick={() => setEditModal((p) => ({ ...p, visible: false }))} className="btn btn-secondary">
                取消
              </button>
              <button disabled={editModal.saving} onClick={saveSkuModal} className="btn btn-primary">
                保存
              </button>
            </div>
          </>
        }
      >
        <div className="space-y-3 text-xs">
          <div>
            <label className="mb-1 block font-medium text-slate-700">所属游戏（父级）</label>
            <select
              className="input"
              value={editModal.gameId ?? ''}
              onChange={(e) =>
                setEditModal((p) => ({
                  ...p,
                  gameId: e.target.value ? Number(e.target.value) : null
                }))
              }
            >
              <option value="">未分组（不归属任何游戏）</option>
              {gameList.map((g) => (
                <option key={g.id} value={g.id}>
                  {g.gameName}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">
              包名 (Package Name)（可选，留空自动继承所属游戏包名）
            </label>
            <input
              className="input"
              value={editModal.packageName}
              onChange={(e) => setEditModal((p) => ({ ...p, packageName: e.target.value }))}
              placeholder={
                selectedEditGamePkg
                  ? `留空则自动继承：${selectedEditGamePkg}`
                  : '可先留空，查询前补全（如 com.gaijingames.wtm）'
              }
            />
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">SKU ID *</label>
            <input
              className="input"
              value={editModal.skuId}
              onChange={(e) => setEditModal((p) => ({ ...p, skuId: e.target.value }))}
              placeholder="anniversary_3_package_1st"
            />
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">商品类型</label>
            <select
              className="input"
              value={editModal.productType}
              onChange={(e) => setEditModal((p) => ({ ...p, productType: e.target.value }))}
            >
              <option value="INAPP">INAPP（一次性商品）</option>
              <option value="SUBS">SUBS（订阅商品）</option>
            </select>
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">SKU 中文名称（可选，便于识别）</label>
            <input
              className="input"
              value={editModal.skuName}
              onChange={(e) => setEditModal((p) => ({ ...p, skuName: e.target.value }))}
              placeholder="例如：3rd Ticket Pack 22刀的"
            />
          </div>
        </div>
      </Modal>

      {/* 新增 / 编辑 游戏（父级）弹窗 */}
      <Modal
        open={gameModal.visible}
        title={gameModal.id ? '编辑游戏分组' : '新增游戏分组'}
        onClose={() => setGameModal((p) => ({ ...p, visible: false }))}
        footer={
          <>
            <div>
              {gameModal.id && (
                <button onClick={deleteGameFromModal} className="btn btn-danger-outline btn-sm">
                  删除游戏
                </button>
              )}
            </div>
            <div className="flex gap-2">
              <button onClick={() => setGameModal((p) => ({ ...p, visible: false }))} className="btn btn-secondary">
                取消
              </button>
              <button disabled={gameModal.saving} onClick={saveGameModal} className="btn btn-primary">
                保存
              </button>
            </div>
          </>
        }
      >
        <div className="space-y-3 text-xs">
          <div>
            <label className="mb-1 block font-medium text-slate-700">游戏名称 *</label>
            <input
              className="input"
              value={gameModal.gameName}
              onChange={(e) => setGameModal((p) => ({ ...p, gameName: e.target.value }))}
              placeholder="例如：战争雷霆 / AI恋人"
            />
          </div>
          <div>
            <label className="mb-1 block font-medium text-slate-700">
              默认包名 (Package Name)（填写后，其下 SKU 无需重复填包名）
            </label>
            <input
              className="input"
              value={gameModal.packageName}
              onChange={(e) => setGameModal((p) => ({ ...p, packageName: e.target.value }))}
              placeholder="例如：com.gaijingames.wtm"
            />
          </div>
        </div>
      </Modal>
    </div>
  )
}
