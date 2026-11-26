import React, { createContext, useCallback, useContext, useEffect, useState } from 'react'
import http from '@/api/http'

export interface MenuItem {
  id: number
  title: string
  path: string
  component: string
  permCode: string
  sortOrder: number
}

export interface UserInfo {
  id: number
  username: string
  email: string
  nickname: string
  dailyQuota: number
  usedQuotaToday: number
  allowedCountries: string
  apiKey: string
  roles: string[]
  permissions: string[]
  menus: MenuItem[]
}

interface AuthContextValue {
  token: string
  user: UserInfo | null
  loading: boolean
  setToken: (token: string) => void
  fetchMe: () => Promise<UserInfo | null>
  logout: () => void
  hasPerm: (perm: string) => boolean
}

const AuthContext = createContext<AuthContextValue | null>(null)

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [token, setTokenState] = useState<string>(() => localStorage.getItem('gp_token') || '')
  const [user, setUser] = useState<UserInfo | null>(null)
  const [loading, setLoading] = useState<boolean>(() => Boolean(localStorage.getItem('gp_token')))

  const setToken = useCallback((newToken: string) => {
    localStorage.setItem('gp_token', newToken)
    setTokenState(newToken)
  }, [])

  const logout = useCallback(() => {
    localStorage.removeItem('gp_token')
    setTokenState('')
    setUser(null)
  }, [])

  const fetchMe = useCallback(async () => {
    const tk = localStorage.getItem('gp_token')
    if (!tk) {
      setUser(null)
      setLoading(false)
      return null
    }
    try {
      const { data } = await http.get<UserInfo>('/auth/me')
      setUser(data)
      return data
    } catch {
      logout()
      return null
    } finally {
      setLoading(false)
    }
  }, [logout])

  useEffect(() => {
    if (token && !user) {
      fetchMe()
    } else {
      setLoading(false)
    }
  }, [token, user, fetchMe])

  const hasPerm = useCallback(
    (perm: string) => Boolean(user?.permissions?.includes(perm)),
    [user]
  )

  return (
    <AuthContext.Provider value={{ token, user, loading, setToken, fetchMe, logout, hasPerm }}>
      {children}
    </AuthContext.Provider>
  )
}

export function useAuth() {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used within AuthProvider')
  return ctx
}
