import React, { Suspense } from 'react'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { AuthProvider, useAuth } from '@/context/AuthContext'
import { ToastProvider } from '@/context/ToastContext'
import { MainLayout } from '@/layouts/MainLayout'
import { LoginPage } from '@/pages/LoginPage'
import { RegisterPage } from '@/pages/RegisterPage'
import { ForgotPasswordPage } from '@/pages/ForgotPasswordPage'
import { QueryPage } from '@/pages/QueryPage'
import { BatchTasksPage } from '@/pages/BatchTasksPage'
import { HistoryPage } from '@/pages/HistoryPage'
import { CatalogPage } from '@/pages/CatalogPage'
import { ProfilePage } from '@/pages/ProfilePage'
import { DashboardPage } from '@/pages/admin/DashboardPage'
import { AdminUsersPage } from '@/pages/admin/AdminUsersPage'
import { AdminRolesPage } from '@/pages/admin/AdminRolesPage'
import { AdminGpAccountsPage } from '@/pages/admin/AdminGpAccountsPage'
import { AdminProxiesPage } from '@/pages/admin/AdminProxiesPage'
import { AdminCatalogPage } from '@/pages/admin/AdminCatalogPage'
import { AdminSettingsPage } from '@/pages/admin/AdminSettingsPage'
import { AdminLogsPage } from '@/pages/admin/AdminLogsPage'

function ProtectedRoute({ children }: { children: React.ReactNode }) {
  const { token, loading } = useAuth()
  if (loading) {
    return <div className="flex min-h-screen items-center justify-center text-sm text-slate-500">加载中...</div>
  }
  if (!token) {
    return <Navigate to="/login" replace />
  }
  return <>{children}</>
}

export function App() {
  return (
    <ToastProvider>
      <AuthProvider>
        <BrowserRouter>
          <Suspense fallback={<div className="p-6 text-sm text-slate-500">页面加载中...</div>}>
            <Routes>
              <Route path="/login" element={<LoginPage />} />
              <Route path="/register" element={<RegisterPage />} />
              <Route path="/forgot-password" element={<ForgotPasswordPage />} />
              <Route
                path="/"
                element={
                  <ProtectedRoute>
                    <MainLayout />
                  </ProtectedRoute>
                }
              >
                <Route index element={<Navigate to="/query" replace />} />
                <Route path="query" element={<QueryPage />} />
                <Route path="batch-tasks" element={<BatchTasksPage />} />
                <Route path="history" element={<HistoryPage />} />
                <Route path="catalog" element={<CatalogPage />} />
                <Route path="profile" element={<ProfilePage />} />
                <Route path="admin/dashboard" element={<DashboardPage />} />
                <Route path="admin/users" element={<AdminUsersPage />} />
                <Route path="admin/roles" element={<AdminRolesPage />} />
                <Route path="admin/gp-accounts" element={<AdminGpAccountsPage />} />
                <Route path="admin/proxies" element={<AdminProxiesPage />} />
                <Route path="admin/sku-catalog" element={<AdminCatalogPage />} />
                <Route path="admin/settings" element={<AdminSettingsPage />} />
                <Route path="admin/logs" element={<AdminLogsPage />} />
              </Route>
              <Route path="*" element={<Navigate to="/query" replace />} />
            </Routes>
          </Suspense>
        </BrowserRouter>
      </AuthProvider>
    </ToastProvider>
  )
}

export default App
