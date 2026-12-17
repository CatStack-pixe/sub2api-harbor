<template>
  <BaseDialog :show="true" :title="t(`privatePool.import.${kind}`)" width="wide" @close="emit('close')">
    <div class="space-y-4">
      <p class="text-sm text-gray-600 dark:text-gray-300">{{ t('privatePool.importHelp') }}</p>
      <input type="file" accept=".json,.xlsx,.txt" multiple class="input" :disabled="busy" @change="choose">
      <p v-if="fileNames" class="text-xs text-gray-500">{{ fileNames }}</p>
      <label v-if="kind === 'accounts'" class="block">
        <span class="input-label">{{ t('privatePool.group') }}</span>
        <select v-model.number="groupId" class="input">
          <option :value="0">{{ t('privatePool.noDefaultGroup') }}</option>
          <option v-for="group in groups" :key="group.id" :value="group.id">{{ group.name }} · {{ group.platform }}</option>
        </select>
      </label>
      <label v-if="kind === 'accounts'" class="block">
        <span class="input-label">{{ t('privatePool.defaultProxy') }}</span>
        <select v-model.number="proxyId" class="input">
          <option :value="0">{{ t('privatePool.noDefaultProxy') }}</option>
          <option v-for="proxy in proxies.filter(item => item.status === 'active')" :key="proxy.id" :value="proxy.id">{{ proxy.name }}</option>
        </select>
      </label>
      <p v-if="parseError" class="text-sm text-red-600" role="alert">{{ t('privatePool.parseError') }}</p>
      <div v-if="names.length" class="max-h-48 overflow-auto rounded-lg border p-3">
        <p class="mb-2 text-sm font-medium">{{ t('privatePool.preview', { count: names.length }) }}</p>
        <ul class="space-y-1 text-xs"><li v-for="(name, index) in names.slice(0, 30)" :key="index">{{ name }}</li></ul>
      </div>
      <div v-if="report" class="rounded-lg bg-gray-50 p-3 text-sm dark:bg-dark-800" role="status">
        {{ t('privatePool.importResult', { created: report.created, reused: report.reused, failed: report.failed }) }}
        <ul v-if="report.errors?.length" class="mt-2 max-h-32 space-y-1 overflow-auto text-xs text-amber-700 dark:text-amber-300">
          <li v-for="(error, index) in report.errors" :key="index">
            {{ t('privatePool.rowError', { row: error.row, code: safeCode(error.code) }) }}
          </li>
        </ul>
      </div>
      <div class="flex justify-end gap-2 border-t border-gray-200 pt-4 dark:border-dark-700">
        <button class="btn btn-secondary" :disabled="busy" @click="emit('close')">{{ t('common.close') }}</button>
        <button v-if="!report" class="btn btn-primary" :disabled="busy || !rows" @click="preview">
          {{ busy ? t('common.processing') : t('privatePool.previewButton') }}
        </button>
        <button v-if="report && report.failed === 0 && rows && !completed" class="btn btn-primary" :disabled="busy" @click="commit">
          {{ busy ? t('common.processing') : t('privatePool.commitImport') }}
        </button>
        <button v-if="completed" class="btn btn-primary" @click="emit('close')">{{ t('common.close') }}</button>
      </div>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import * as XLSX from 'xlsx'
import { useI18n } from 'vue-i18n'
import { privatePoolAPI as api } from '@/api/privatePool'
import BaseDialog from '@/components/common/BaseDialog.vue'
import type { PoolGroup, PoolImport, PoolProxy, PoolProxyGroup, ImportReport, ImportResource } from '@/types/privatePool'

const props = defineProps<{ kind: ImportResource; groups: PoolGroup[]; proxies: PoolProxy[]; proxyGroups: PoolProxyGroup[] }>()
const emit = defineEmits<{ close: []; imported: []; denied: [] }>()
const { t } = useI18n()
const files = ref<File[]>([])
const rows = ref<PoolImport>()
const report = ref<ImportReport>()
const parseError = ref(false)
const busy = ref(false)
const completed = ref(false)
const groupId = ref(0)
const proxyId = ref(0)
const names = computed(() => props.kind === 'accounts' ? rows.value?.accounts.map(item => item.name) ?? [] : rows.value?.proxies.map(item => item.name) ?? [])
const fileNames = computed(() => files.value.map(file => file.name).join(', '))

function choose(event: Event) {
  const input = event.target as HTMLInputElement
  files.value = Array.from(input.files ?? []).filter(file => /\.(json|xlsx|txt)$/i.test(file.name) && file.size <= 10 * 1024 * 1024)
  input.value = ''
  rows.value = undefined
  report.value = undefined
  parseError.value = files.value.length === 0
}

function asObject(value: unknown): Record<string, unknown> {
  return value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, unknown> : {}
}
function text(value: unknown) { return typeof value === 'string' ? value.trim() : '' }
function safeCode(value: string) { return /^[a-z0-9_.-]{1,64}$/i.test(value) ? value : 'invalid_row' }

function parseProxy(line: string, index: number) {
  const match = line.trim().match(/^(https?|socks5h?):\/\/(?:([^:@\[\]]+):([^@\[\]]+)@)?(\[[0-9a-f:.]+\]|[^:\[\]]+):(\d+)$/i)
  if (!match) return null
  const port = Number(match[5])
  if (!Number.isInteger(port) || port < 1 || port > 65535) return null
  return { proxy_key: `proxy-${index + 1}`, name: `proxy-${index + 1}`, protocol: match[1].toLowerCase() as PoolImport['proxies'][number]['protocol'],
    host: match[4].replace(/^\[|\]$/g, ''), port, ...(match[2] ? { username: match[2] } : {}),
    ...(match[3] ? { password: match[3] } : {}) }
}

function credentialsOf(account: Record<string, unknown>) {
  const credentials = asObject(account.credentials)
  const extra = asObject(account.extra)
  const apiKey = text(credentials.api_key ?? credentials.access_token ?? credentials.token ?? account.api_key)
  const cookie = text(credentials.tokenrhythm_cookie ?? credentials.cookie ?? extra.tokenrhythm_cookie)
  return { apiKey, cookie }
}

async function parseFiles(): Promise<PoolImport> {
  const accounts: PoolImport['accounts'] = []
  const proxies: PoolImport['proxies'] = []
  for (const file of files.value) {
    if (/\.txt$/i.test(file.name)) {
      if (props.kind !== 'proxies') throw new Error()
      file.text().then // feature detection for older runtimes
      const lines = (await file.text()).split(/\r?\n/).filter(Boolean)
      lines.forEach((line, index) => {
        const proxy = parseProxy(line, proxies.length + index)
        if (!proxy) throw new Error()
        proxies.push(proxy)
      })
      continue
    }
    let payload: unknown
    if (/\.xlsx$/i.test(file.name)) {
      const workbook = XLSX.read(await file.arrayBuffer(), { type: 'array' })
      const sheet = workbook.Sheets[workbook.SheetNames[0] ?? '']
      if (!sheet) throw new Error()
      payload = XLSX.utils.sheet_to_json(sheet, { defval: '' })
      if (props.kind === 'accounts') throw new Error()
    } else payload = JSON.parse(await file.text())
    if (props.kind === 'proxies') {
      const data = Array.isArray(payload) ? { proxies: payload } : asObject(payload)
      const items = Array.isArray(data.proxies) ? data.proxies : []
      items.forEach((raw, index) => {
        const item = asObject(raw)
        const host = text(item.host)
        const port = Number(item.port)
        if (!host || !Number.isInteger(port) || port < 1 || port > 65535) throw new Error()
        proxies.push({
          proxy_key: text(item.proxy_key) || `proxy-${proxies.length + index + 1}`,
          name: text(item.name) || `proxy-${proxies.length + 1}`,
          protocol: (['http', 'https', 'socks5', 'socks5h'].includes(text(item.protocol)) ? text(item.protocol) : 'http') as PoolImport['proxies'][number]['protocol'],
          host, port, ...(text(item.username) ? { username: text(item.username) } : {}),
          ...(text(item.password) ? { password: text(item.password) } : {})
        })
      })
    } else {
      const data = asObject(payload)
      const items = Array.isArray(payload) ? payload : Array.isArray(data.accounts) ? data.accounts : []
      if (!items.length) throw new Error()
      items.forEach((raw, index) => {
        const item = asObject(raw)
        const { apiKey, cookie } = credentialsOf(item)
        const platform = text(item.platform)
        const name = text(item.name) || `${platform || 'account'}-${accounts.length + 1}`
        if (!apiKey || !platform) throw new Error()
        const account = {
          name, platform, type: 'apikey' as const, credentials: {
            api_key: apiKey, ...(cookie ? { tokenrhythm_cookie: cookie } : {})
          }, group_ids: Array.isArray(item.group_ids) ? item.group_ids.filter(Number.isSafeInteger) as number[] : [],
          proxy_id: Number.isSafeInteger(item.proxy_id) && Number(item.proxy_id) > 0
            ? Number(item.proxy_id) : proxyId.value || undefined,
          proxy_key: text(item.proxy_key) || undefined
        }
        if (groupId.value && props.groups.some(group => group.id === groupId.value && group.platform === platform)) account.group_ids = [groupId.value]
        if (!account.group_ids.length || account.group_ids.some(id => !props.groups.some(group => group.id === id && group.platform === platform))) throw new Error()
        if (account.proxy_id && !props.proxies.some(proxy => proxy.id === account.proxy_id)) throw new Error()
        if (!account.proxy_id && !account.proxy_key) throw new Error()
        accounts.push(account)
        void index
      })
    }
  }
  if (!accounts.length && !proxies.length) throw new Error()
  return { accounts, proxies }
}

async function run(dryRun: boolean) {
  if (!rows.value || busy.value) return
  busy.value = true
  try {
    report.value = await api.importRows(props.kind, rows.value, dryRun)
    if (!dryRun && report.value.failed === 0) {
      completed.value = true
      emit('imported')
    }
  } catch (error) {
    if ((error as { status?: number }).status === 403) emit('denied')
    else parseError.value = true
  } finally { busy.value = false }
}
async function preview() {
  try {
    rows.value = await parseFiles()
    await run(true)
  } catch { parseError.value = true }
}
function commit() { void run(false) }
</script>
