<template>
  <BaseDialog :show="true" :title="t(`privatePool.import.${kind}`)" width="wide" @close="emit('close')">
    <div class="space-y-4">
      <p class="text-sm text-gray-600 dark:text-dark-300">{{ t('privatePool.importHelp') }}</p>
      <div v-if="kind === 'proxies'" class="space-y-2 rounded-lg border border-gray-200 p-3 dark:border-dark-700">
        <label class="block">
          <span class="input-label">{{ t('privatePool.subscriptionUrl') }}</span>
          <input v-model.trim="subscriptionUrl" type="url" class="input" autocomplete="off" spellcheck="false"
            :placeholder="t('privatePool.subscriptionUrlPlaceholder')" :disabled="busy" @input="resetPreview">
        </label>
        <p class="text-xs text-gray-500">{{ t('privatePool.subscriptionHelp') }}</p>
        <button type="button" class="btn btn-secondary" :disabled="busy || !subscriptionUrl"
          @click="loadSubscription">
          {{ busy ? t('common.processing') : t('privatePool.loadSubscription') }}
        </button>
        <p v-if="subscriptionErrorReason" class="text-sm text-red-600" role="alert">
          {{ subscriptionErrorText }}
        </p>
        <div v-if="subscriptionProtocols && rows" class="space-y-1 text-xs text-gray-600 dark:text-dark-300">
          <p>{{ Object.entries(subscriptionProtocols).map(([protocol, count]) => `${protocol}: ${count}`).join(' · ') }}</p>
          <p v-if="subscriptionSkipped > 0">{{ t('privatePool.subscriptionSkipped', { count: subscriptionSkipped }) }}</p>
        </div>
        <label v-if="subscriptionInsecureCount > 0 && rows" class="flex items-start gap-2 text-sm text-amber-700 dark:text-amber-300">
          <input v-model="acknowledgeInsecureTLS" type="checkbox" class="mt-1">
          <span>{{ t('privatePool.subscriptionInsecureAck', { count: subscriptionInsecureCount }) }}</span>
        </label>
      </div>
      <div
        class="flex items-center justify-between gap-3 rounded-lg border border-dashed px-4 py-3 transition-colors"
        :class="dragActive
          ? 'border-primary-400 bg-primary-50/70 dark:border-primary-500 dark:bg-primary-900/20'
          : 'border-gray-300 bg-gray-50 dark:border-dark-600 dark:bg-dark-800'"
        @dragenter.prevent="handleDragEnter"
        @dragover.prevent
        @dragleave.prevent="handleDragLeave"
        @drop.prevent="handleDrop"
      >
        <div class="min-w-0">
          <div class="truncate text-sm text-gray-700 dark:text-dark-200" :title="fileListTitle">
            {{ selectedFilesLabel || t('admin.accounts.dataImportSelectFile') }}
          </div>
          <div class="text-xs text-gray-500 dark:text-dark-400">JSON / Excel (.json, .xlsx){{ kind === 'proxies' ? ' / text (.txt)' : '' }}</div>
        </div>
        <button type="button" class="btn btn-secondary shrink-0" :disabled="busy" @click="openFilePicker">
          {{ t('common.chooseFile') }}
        </button>
      </div>
      <input
        ref="fileInput"
        type="file"
        class="hidden"
        :accept="kind === 'proxies' ? '.json,.xlsx,.txt' : '.json,.xlsx'"
        multiple
        :disabled="busy"
        @change="handleFileChange"
      >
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
      <p v-if="skippedRows > 0" class="text-sm text-amber-700 dark:text-amber-300">
        {{ t('privatePool.skippedRows', { count: skippedRows }) }}
      </p>
      <div v-if="names.length" class="space-y-2 rounded-xl border border-gray-200 p-4 dark:border-dark-700">
        <p class="text-sm font-medium text-gray-900 dark:text-white">{{ t('privatePool.preview', { count: names.length }) }}</p>
        <ul class="max-h-48 space-y-1 overflow-auto rounded-lg bg-gray-50 p-3 text-xs dark:bg-dark-800">
          <li v-for="(name, index) in names.slice(0, 30)" :key="index">{{ name }}</li>
          <li v-if="names.length > 30" class="text-gray-500">{{ t('privatePool.previewMore', { count: names.length - 30 }) }}</li>
        </ul>
      </div>
      <div v-if="report" class="space-y-2 rounded-xl border border-gray-200 p-4 dark:border-dark-700" role="status">
        <div class="text-sm font-medium text-gray-900 dark:text-white">{{ t('privatePool.importResult', { created: report.created, reused: report.reused, failed: report.failed }) }}</div>
        <ul v-if="report.errors?.length" class="max-h-48 space-y-1 overflow-auto rounded-lg bg-gray-50 p-3 text-xs text-amber-700 dark:bg-dark-800 dark:text-amber-300">
          <li v-for="(error, index) in report.errors" :key="index">
            {{ t('privatePool.rowError', { row: error.row, code: safeCode(error.code) }) }}
          </li>
        </ul>
      </div>
    </div>
    <template #footer>
      <div class="flex justify-end gap-3">
        <button class="btn btn-secondary" type="button" :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button v-if="!report" class="btn btn-primary" type="button" :disabled="busy || (!rows && !files.length)" @click="preview">
          {{ busy ? t('common.processing') : t('privatePool.previewButton') }}
        </button>
        <button v-if="report && report.failed === 0 && rows && !completed" class="btn btn-primary" type="button"
          :disabled="busy || (subscriptionInsecureCount > 0 && !acknowledgeInsecureTLS)" @click="commit">
          {{ busy ? t('common.processing') : t('privatePool.commitImport') }}
        </button>
        <button v-if="completed" class="btn btn-primary" type="button" @click="emit('close')">{{ t('common.close') }}</button>
      </div>
    </template>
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
const subscriptionUrl = ref('')
const subscriptionErrorReason = ref('')
const subscriptionProtocols = ref<Record<string, number>>()
const subscriptionSkipped = ref(0)
const subscriptionInsecureCount = ref(0)
const acknowledgeInsecureTLS = ref(false)
const rows = ref<PoolImport>()
const report = ref<ImportReport>()
const parseError = ref(false)
const busy = ref(false)
const completed = ref(false)
const groupId = ref(0)
const proxyId = ref(0)
const skippedRows = ref(0)
const fileInput = ref<HTMLInputElement | null>(null)
const dragDepth = ref(0)
const dragActive = computed(() => dragDepth.value > 0)
const subscriptionErrorText = computed(() => {
  const messages: Record<string, string> = {
    SUBSCRIPTION_FETCH_FAILED: 'privatePool.subscriptionFetchFailed',
    SUBSCRIPTION_NO_SUPPORTED_NODES: 'privatePool.subscriptionNoNodes',
    SUBSCRIPTION_TOO_MANY_NODES: 'privatePool.subscriptionTooMany',
    SUBSCRIPTION_RUNTIME_UNAVAILABLE: 'privatePool.subscriptionRuntimeUnavailable',
    SUBSCRIPTION_IMPORT_INVALID: 'privatePool.subscriptionImportInvalid'
  }
  return t(messages[subscriptionErrorReason.value] || 'privatePool.subscriptionError')
})
const names = computed(() => props.kind === 'accounts' ? rows.value?.accounts.map(item => item.name) ?? [] : rows.value?.proxies.map(item => item.name) ?? [])
const fileNames = computed(() => files.value.map(file => file.name).join(', '))
const selectedFilesLabel = computed(() => {
  if (files.value.length === 0) return ''
  if (files.value.length === 1) return files.value[0]?.name || ''
  return t('admin.accounts.selectedCount', { count: files.value.length })
})
const fileListTitle = computed(() => fileNames.value)

function choose(sourceFiles: FileList | File[] | null | undefined) {
  resetPreview()
  subscriptionUrl.value = ''
  files.value = Array.from(sourceFiles ?? []).filter(file => (
    (props.kind === 'proxies' ? /\.(json|xlsx|txt)$/i.test(file.name) : /\.(json|xlsx)$/i.test(file.name)) &&
    file.size <= 10 * 1024 * 1024
  ))
  parseError.value = files.value.length === 0
}

function resetPreview() {
  files.value = []
  rows.value = undefined
  subscriptionErrorReason.value = ''
  subscriptionProtocols.value = undefined
  subscriptionSkipped.value = 0
  subscriptionInsecureCount.value = 0
  acknowledgeInsecureTLS.value = false
  report.value = undefined
  skippedRows.value = 0
  parseError.value = false
  completed.value = false
}

function openFilePicker() {
  fileInput.value?.click()
}

function handleFileChange(event: Event) {
  const input = event.target as HTMLInputElement
  choose(input.files)
  input.value = ''
}

function handleDragEnter() {
  if (!busy.value) dragDepth.value += 1
}

function handleDragLeave() {
  dragDepth.value = Math.max(0, dragDepth.value - 1)
}

function handleDrop(event: DragEvent) {
  dragDepth.value = 0
  if (!busy.value) choose(event.dataTransfer?.files)
}

function asObject(value: unknown): Record<string, unknown> {
  return value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, unknown> : {}
}
function text(value: unknown) { return typeof value === 'string' ? value.trim() : '' }
function cellText(value: unknown) { return String(value ?? '').trim() }
function safeCode(value: string) { return /^[a-z0-9_.-]{1,64}$/i.test(value) ? value : 'invalid_row' }

function parseProxy(line: string, index: number) {
  const match = line.trim().match(/^(https?|socks5h?):\/\/(?:([^:@\[\]]+):([^@\[\]]+)@)?(\[[0-9a-f:.]+\]|[^:\[\]]+):(\d+)$/i)
  if (!match) return null
  const port = Number(match[5])
  if (!Number.isInteger(port) || port < 1 || port > 65535) return null
  return { proxy_key: `proxy-${index + 1}`, name: `proxy-${index + 1}`, protocol: (match[1].toLowerCase() === 'socks5h' ? 'socks5' : match[1].toLowerCase()) as PoolImport['proxies'][number]['protocol'],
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
  skippedRows.value = 0
  for (const file of files.value) {
    if (/\.txt$/i.test(file.name)) {
      if (props.kind !== 'proxies') throw new Error()
      const lines = (await file.text()).split(/\r?\n/).filter(Boolean)
      lines.forEach(line => {
        const proxy = parseProxy(line, proxies.length)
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
      const sheetRows = XLSX.utils.sheet_to_json<Record<string, unknown>>(sheet, { defval: '' })
      if (props.kind === 'accounts') {
        const normalize = (value: string) => value.replace(/[\s_()-]/g, '').toLowerCase()
        const get = (row: Record<string, unknown>, names: string[]) => {
          const wanted = new Set(names.map(normalize))
          const key = Object.keys(row).find(candidate => wanted.has(normalize(candidate)))
          return key ? cellText(row[key]) : ''
        }
        for (const row of sheetRows) {
          const status = get(row, ['状态', 'status']).toLowerCase()
          const apiKey = get(row, ['API Key', 'APIKey', 'api_key'])
          const cookie = get(row, ['Cookie', 'cookie'])
          if ((status !== '成功' && status !== 'success') || !apiKey || !cookie) {
            skippedRows.value++
            continue
          }
          const group = props.groups.find(item => item.id === groupId.value && item.platform === 'tokenrhythm')
          const proxy = props.proxies.find(item => item.id === proxyId.value && item.status === 'active')
          if (!group || !proxy) throw new Error()
          const phone = get(row, ['电话号码', '手机号', 'phone', 'phone_number'])
          accounts.push({
            name: phone || `tokenrhythm-${accounts.length + 1}`,
            platform: 'tokenrhythm',
            type: 'apikey',
            credentials: { api_key: apiKey, tokenrhythm_cookie: cookie },
            group_ids: [group.id],
            proxy_id: proxy.id
          })
        }
        continue
      }
      payload = sheetRows
    } else payload = JSON.parse(await file.text())
    if (props.kind === 'proxies') {
      const data = Array.isArray(payload) ? { proxies: payload } : asObject(payload)
      const items = Array.isArray(data.proxies) ? data.proxies : []
      items.forEach(raw => {
        const item = asObject(raw)
        const host = text(item.host)
        const port = Number(item.port)
        if (!host || !Number.isInteger(port) || port < 1 || port > 65535) throw new Error()
        proxies.push({
          proxy_key: text(item.proxy_key) || `proxy-${proxies.length + 1}`,
          name: text(item.name) || `proxy-${proxies.length + 1}`,
          protocol: (text(item.protocol) === 'socks5h' ? 'socks5' : (['http', 'https', 'socks5'].includes(text(item.protocol)) ? text(item.protocol) : 'http')) as PoolImport['proxies'][number]['protocol'],
          host, port, ...(text(item.username) ? { username: text(item.username) } : {}),
          ...(text(item.password) ? { password: text(item.password) } : {})
        })
      })
    } else {
      const data = asObject(payload)
      const items = Array.isArray(payload) ? payload : Array.isArray(data.accounts) ? data.accounts : []
      if (!items.length) throw new Error()
      items.forEach(raw => {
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
            ? Number(item.proxy_id) : proxyId.value || undefined
        }
        if (groupId.value && props.groups.some(group => group.id === groupId.value && group.platform === platform)) account.group_ids = [groupId.value]
        if (!account.group_ids.length || account.group_ids.some(id => !props.groups.some(group => group.id === id && group.platform === platform))) throw new Error()
        if (account.proxy_id && !props.proxies.some(proxy => proxy.id === account.proxy_id)) throw new Error()
        if (!account.proxy_id) throw new Error()
        accounts.push(account)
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
    report.value = await api.importRows(props.kind, rows.value, dryRun, acknowledgeInsecureTLS.value)
    if (!dryRun && report.value.failed === 0) {
      completed.value = true
      emit('imported')
    }
  } catch (error) {
    if ((error as { status?: number }).status === 403) emit('denied')
    else {
      const reason = (error as { reason?: string }).reason
      if (typeof reason === 'string' && reason.startsWith('SUBSCRIPTION_')) subscriptionErrorReason.value = reason
      else parseError.value = true
    }
  } finally { busy.value = false }
}
async function preview() {
  try {
    if (!rows.value) rows.value = await parseFiles()
    await run(true)
  } catch { parseError.value = true }
}
async function loadSubscription() {
  if (busy.value || !subscriptionUrl.value.trim()) return
  const url = subscriptionUrl.value.trim()
  resetPreview()
  busy.value = true
  try {
    const result = await api.previewProxySubscription(url)
    if (!result.proxies.length) throw new Error('empty_subscription')
    subscriptionProtocols.value = result.protocols
    subscriptionSkipped.value = result.skipped
    subscriptionInsecureCount.value = result.insecure_count
    rows.value = { accounts: [], proxies: result.proxies }
    subscriptionUrl.value = ''
    report.value = await api.importRows('proxies', rows.value, true)
  } catch (error) {
    if ((error as { status?: number }).status === 403) emit('denied')
    else {
      const reason = (error as { reason?: string }).reason
      subscriptionErrorReason.value = typeof reason === 'string' && reason.startsWith('SUBSCRIPTION_')
        ? reason : 'SUBSCRIPTION_NO_SUPPORTED_NODES'
    }
  } finally {
    busy.value = false
  }
}
function commit() { void run(false) }
</script>
