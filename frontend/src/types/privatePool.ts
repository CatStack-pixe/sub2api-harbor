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
  subscription_type?: string
  rate_multiplier?: number
}

export interface PoolAccount extends Named {
  platform: string
  type: string
  group_ids: number[]
  proxy_id: number
  status: PoolStatus | 'inactive' | 'error' | 'expired'
  schedulable: boolean
  error_message?: string | null
  rate_limit_reset_at?: string | null
  overload_until?: string | null
  temp_unschedulable_until?: string | null
  temp_unschedulable_reason?: string | null
  quota_limit?: number
  quota_used?: number
  quota_daily_limit?: number
  quota_daily_used?: number
  quota_weekly_limit?: number
  quota_weekly_used?: number
  extra?: Record<string, unknown>
  credentials?: Record<string, unknown>
  parent_email?: string
  concurrency?: number
  current_concurrency?: number
  current_window_cost?: number
  active_sessions?: number
  current_rpm?: number
  priority?: number
  last_used_at?: string | null
  created_at?: string | null
}

export interface PoolProxy extends Named {
  protocol: ProxyProtocol | 'vless' | 'hysteria2'
  host: string
  port: number
  managed?: boolean
  username?: string | null
  proxy_group_id: number | null
  proxy_group_name?: string | null
  account_count: number
  status: PoolStatus | 'expired'
  latency_ms?: number | null
  latency_status?: 'success' | 'failed'
  latency_message?: string
  ip_address?: string
  country?: string
  country_code?: string
  region?: string
  city?: string
  quality_status?: 'healthy' | 'warn' | 'challenge' | 'failed'
  quality_score?: number | null
  quality_grade?: string
  quality_summary?: string
  quality_checked?: number | null
  latency_checked_at?: string | null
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
  notes?: string | null
  type: string
  credentials: Record<string, unknown>
  extra?: Record<string, unknown>
  group_ids: number[]
  proxy_id: number
  concurrency?: number
  load_factor?: number | null
  priority?: number
  rate_multiplier?: number
  expires_at?: number | null
  auto_pause_on_expired?: boolean
}

export interface ProxyInput {
  name: string
  protocol: ProxyProtocol | 'vless' | 'hysteria2'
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
  proxies: (ProxyInput & {
    proxy_key?: string
    mihomo_config?: Record<string, unknown>
    insecure_tls?: boolean
  })[]
}

export interface ImportReport {
  created: number
  reused: number
  failed: number
  errors?: { row: number; kind: 'proxy' | 'account'; code: string }[]
}
