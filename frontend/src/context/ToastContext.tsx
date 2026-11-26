import React, { createContext, useCallback, useContext, useState } from 'react'
import { CheckCircle2, AlertTriangle, XCircle, X } from 'lucide-react'

type ToastType = 'success' | 'warning' | 'error'

interface ToastItem {
  id: number
  type: ToastType
  message: string
}

interface ToastContextValue {
  showToast: (message: string, type?: ToastType) => void
  success: (message: string) => void
  warning: (message: string) => void
  error: (message: string) => void
}

const ToastContext = createContext<ToastContextValue | null>(null)

export function ToastProvider({ children }: { children: React.ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([])

  const showToast = useCallback((message: string, type: ToastType = 'success') => {
    const id = Date.now() + Math.random()
    setItems((prev) => [...prev, { id, type, message }])
    setTimeout(() => {
      setItems((prev) => prev.filter((t) => t.id !== id))
    }, 3600)
  }, [])

  const value: ToastContextValue = {
    showToast,
    success: (m) => showToast(m, 'success'),
    warning: (m) => showToast(m, 'warning'),
    error: (m) => showToast(m, 'error')
  }

  return (
    <ToastContext.Provider value={value}>
      {children}
      <div className="fixed right-4 top-4 z-[9999] flex max-w-sm flex-col gap-2">
        {items.map((item) => (
          <div
            key={item.id}
            className={`flex items-center gap-2.5 rounded-lg border px-4 py-2.5 text-sm font-medium shadow-lg ${
              item.type === 'success'
                ? 'border-emerald-200 bg-emerald-50 text-emerald-800'
                : item.type === 'warning'
                  ? 'border-amber-200 bg-amber-50 text-amber-800'
                  : 'border-red-200 bg-red-50 text-red-800'
            }`}
          >
            {item.type === 'success' && <CheckCircle2 className="h-4 w-4 shrink-0" />}
            {item.type === 'warning' && <AlertTriangle className="h-4 w-4 shrink-0" />}
            {item.type === 'error' && <XCircle className="h-4 w-4 shrink-0" />}
            <span className="flex-1 break-words">{item.message}</span>
            <button
              onClick={() => setItems((prev) => prev.filter((t) => t.id !== item.id))}
              className="opacity-60 hover:opacity-100"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          </div>
        ))}
      </div>
    </ToastContext.Provider>
  )
}

export function useToast() {
  const ctx = useContext(ToastContext)
  if (!ctx) throw new Error('useToast must be used within ToastProvider')
  return ctx
}
