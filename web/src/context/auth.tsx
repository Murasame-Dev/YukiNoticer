import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from 'react'
import { API_ENDPOINTS } from '@/config'
import { apiFetch } from '@/lib/api'
import type { PublicOAuthProvider, UserProfile, UserRole } from '@/types'

interface AuthContextValue {
  user: UserProfile | null
  initialized: boolean
  loading: boolean
  isDemoMode: boolean
  passkeyEnabled: boolean
  oauthProviders: PublicOAuthProvider[]
  login: (input: { username: string; password: string }) => Promise<void>
  register: (input: { username: string; email?: string | null; password: string }) => Promise<void>
  setupAdmin: (input: { username: string; email?: string | null; password: string }) => Promise<void>
  setAuthenticatedUser: (user: UserProfile) => void
  changePassword: (input: { currentPassword: string; newPassword: string }) => Promise<void>
  logout: () => Promise<void>
  switchDemoRole: (role: UserRole) => void
  refresh: () => Promise<void>
}

const AuthContext = createContext<AuthContextValue | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<UserProfile | null>(null)
  const [initialized, setInitialized] = useState<boolean>(true)
  const [loading, setLoading] = useState<boolean>(true)
  const [passkeyEnabled, setPasskeyEnabled] = useState<boolean>(false)
  const [oauthProviders, setOAuthProviders] = useState<PublicOAuthProvider[]>([])

  const refresh = useCallback(async () => {
    setLoading(true)
    try {
      const boot = await apiFetch<{
        initialized: boolean
        passkeyEnabled?: boolean
        oauthProviders?: PublicOAuthProvider[]
      }>(API_ENDPOINTS.bootstrap, {
        skipLoadingBar: true,
      })
      setInitialized(boot.initialized)
      setPasskeyEnabled(Boolean(boot.passkeyEnabled))
      setOAuthProviders(Array.isArray(boot.oauthProviders) ? boot.oauthProviders : [])
      if (!boot.initialized) {
        setUser(null)
        return
      }
      try {
        const me = await apiFetch<{ user: UserProfile }>(API_ENDPOINTS.me, {
          skipLoadingBar: true,
        })
        setUser(me.user)
      } catch {
        setUser(null)
      }
    } catch {
      setUser(null)
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void refresh()
  }, [refresh])

  const login = useCallback(async ({ username, password }: { username: string; password: string }) => {
    const res = await apiFetch<{ user: UserProfile }>(API_ENDPOINTS.login, {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    })
    setUser(res.user)
    setInitialized(true)
  }, [])

  const register = useCallback(
    async ({
      username,
      email,
      password,
    }: {
      username: string
      email?: string | null
      password: string
    }) => {
      const res = await apiFetch<{ user: UserProfile }>(API_ENDPOINTS.register, {
        method: 'POST',
        body: JSON.stringify({ username, email: email || null, password }),
      })
      setUser(res.user)
      setInitialized(true)
    },
    [],
  )

  const setupAdmin = useCallback(
    async ({
      username,
      email,
      password,
    }: {
      username: string
      email?: string | null
      password: string
    }) => {
      const res = await apiFetch<{ user: UserProfile }>(API_ENDPOINTS.setup, {
        method: 'POST',
        body: JSON.stringify({ username, email: email || null, password }),
      })
      setUser(res.user)
      setInitialized(true)
    },
    [],
  )

  const changePassword = useCallback(
    async ({
      currentPassword,
      newPassword,
    }: {
      currentPassword: string
      newPassword: string
    }) => {
      await apiFetch(API_ENDPOINTS.password, {
        method: 'POST',
        body: JSON.stringify({
          current_password: currentPassword,
          new_password: newPassword,
        }),
      })
    },
    [],
  )

  const setAuthenticatedUser = useCallback((nextUser: UserProfile) => {
    setUser(nextUser)
    setInitialized(true)
  }, [])

  const logout = useCallback(async () => {
    await apiFetch(API_ENDPOINTS.logout, { method: 'POST' }).catch(() => undefined)
    setUser(null)
  }, [])

  const switchDemoRole = useCallback((_role: UserRole) => {
    // No-op in backend-authenticated mode
  }, [])

  return (
    <AuthContext.Provider
      value={{
        user,
        initialized,
        loading,
        isDemoMode: __YUKI_DEMO__,
        passkeyEnabled,
        oauthProviders,
        login,
        register,
        setupAdmin,
        setAuthenticatedUser,
        changePassword,
        logout,
        switchDemoRole,
        refresh,
      }}
    >
      {children}
    </AuthContext.Provider>
  )
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used inside AuthProvider')
  return ctx
}
