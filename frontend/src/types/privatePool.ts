import type { ProxyProtocol } from '@/types'

export const poolTabs = ['groups', 'accounts', 'proxies'] as const
export type PoolTab = typeof poolTabs[number]
export type PoolResource = PoolTab | 'proxy-groups'
export type ImportResource = 'accounts' | 'proxies'
export type PoolStatus = 'active' | 'disabled'

export interface PoolSummary {
  groups: number
  accounts: number
  proxies: number
  available_accounts: number
  abnormal_accounts: number
  limits: Partial<Record<PoolTab, number | null>>
  platforms: string[]
}

interface Named {
  id: number
  name: string
}

export interface PoolGroup extends Named {
  platform: string
  status: PoolStatus
  account_count: number
}

export interface PoolAccount extends Named {
  platform: string
  type: 'apikey'
  group_ids: number[]
  proxy_id: number
  status: PoolStatus | 'error' | 'expired'
  concurrency?: number
  priority?: number
  last_used_at?: string | null
  created_at?: string | null
}

export interface PoolProxy extends Named {
  protocol: ProxyProtocol
  host: string
  port: number
  username?: string | null
  proxy_group_id: number | null
  account_count: number
  status: PoolStatus | 'expired'
  expires_at?: string | null
  created_at?: string | null
}

export interface PoolProxyGroup extends Named {
  total_count: number
}

export interface PoolRows {
  groups: PoolGroup
  accounts: PoolAccount
  proxies: PoolProxy
  'proxy-groups': PoolProxyGroup
}
export type PoolRow = PoolRows[PoolResource]

// Secrets are write-only. Owner, billing, scheduling and upstream URL are server-controlled.
export interface AccountInput {
  name: string
  platform: string
  type: 'apikey'
  credentials?: { api_key?: string; tokenrhythm_cookie?: string }
  group_ids: number[]
  proxy_id: number
}

export interface ProxyInput {
  name: string
  protocol: ProxyProtocol
  host: string
  port: number
  username?: string
  password?: string
  proxy_group_id?: number | null
}

export interface PoolInputs {
  groups: { name: string; platform: string }
  accounts: AccountInput
  proxies: ProxyInput
  'proxy-groups': { name: string }
}

export interface PoolImport {
  accounts: (Omit<AccountInput, 'proxy_id'> & { proxy_id?: number; proxy_key?: string })[]
  proxies: (ProxyInput & { proxy_key?: string })[]
}

export interface ImportReport {
  created: number
  reused: number
  failed: number
  errors?: { row: number; kind: 'proxy' | 'account'; code: string }[]
}
