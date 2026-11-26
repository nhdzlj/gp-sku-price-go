import { NavLink, Outlet, useNavigate } from 'react-router-dom'
import {
  Search,
  Layers,
  History,
  BookOpen,
  User,
  LayoutDashboard,
  Users,
  Shield,
  Smartphone,
  Globe,
  Database,
  Settings,
  FileText,
  LogOut
} from 'lucide-react'
import { useAuth } from '@/context/AuthContext'

function iconForPath(path: string) {
  switch (path) {
    case '/query':
      return <Search className="h-4 w-4" />
    case '/batch-tasks':
      return <Layers className="h-4 w-4" />
    case '/history':
      return <History className="h-4 w-4" />
    case '/catalog':
      return <BookOpen className="h-4 w-4" />
    case '/profile':
      return <User className="h-4 w-4" />
    case '/admin/dashboard':
      return <LayoutDashboard className="h-4 w-4" />
    case '/admin/users':
      return <Users className="h-4 w-4" />
    case '/admin/roles':
      return <Shield className="h-4 w-4" />
    case '/admin/gp-accounts':
      return <Smartphone className="h-4 w-4" />
    case '/admin/proxies':
      return <Globe className="h-4 w-4" />
    case '/admin/sku-catalog':
      return <Database className="h-4 w-4" />
    case '/admin/settings':
      return <Settings className="h-4 w-4" />
    case '/admin/logs':
      return <FileText className="h-4 w-4" />
    default:
      return <Search className="h-4 w-4" />
  }
}

export function MainLayout() {
  const { user, logout } = useAuth()
  const navigate = useNavigate()

  const onLogout = () => {
    logout()
    navigate('/login')
  }

  return (
    <div className="flex min-h-screen bg-slate-100">
      <aside className="flex w-56 shrink-0 flex-col bg-slate-900 text-slate-200">
        <div className="border-b border-slate-800 px-4 py-4">
          <div className="text-sm font-bold tracking-wide text-white">GP SKU 全球查价系统</div>
          <div className="mt-0.5 text-[11px] text-slate-400">Go + React Engine</div>
        </div>
        <nav className="flex-1 space-y-1 overflow-y-auto px-2.5 py-3">
          {(user?.menus || []).map((m) => (
            <NavLink
              key={m.id}
              to={m.path}
              className={({ isActive }) =>
                `flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm transition ${
                  isActive
                    ? 'bg-blue-600/20 font-medium text-blue-400'
                    : 'text-slate-300 hover:bg-slate-800 hover:text-white'
                }`
              }
            >
              {iconForPath(m.path)}
              <span className="truncate">{m.title}</span>
            </NavLink>
          ))}
        </nav>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-14 items-center justify-between border-b border-slate-200 bg-white px-5 shadow-sm">
          <div className="flex flex-wrap items-center gap-4 text-xs text-slate-600">
            <span>
              今日配额：
              <strong className="ml-1 text-slate-900">
                {user?.usedQuotaToday ?? 0} / {user?.dailyQuota ?? 0}
              </strong>
            </span>
            <span className="text-slate-300">|</span>
            <span>
              允许国家：
              <strong className="ml-1 text-slate-900">{user?.allowedCountries || '*'}</strong>
            </span>
          </div>
          <div className="flex items-center gap-3">
            <span className="text-sm font-medium text-slate-700">
              {user?.nickname || user?.username}
            </span>
            <button onClick={onLogout} className="btn btn-secondary btn-sm">
              <LogOut className="h-3.5 w-3.5" />
              退出登录
            </button>
          </div>
        </header>

        <main className="flex-1 p-4 md:p-5">
          <Outlet />
        </main>
      </div>
    </div>
  )
}
