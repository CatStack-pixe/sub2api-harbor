/**
 * Centralized platform color definitions.
 *
 * All components that need platform-specific styling should import from here
 * instead of defining their own color mappings. Platforms registered only on
 * the server (see constants/platformCatalog) use the neutral *_DEFAULT styles.
 */

import { getPlatformSpec } from '@/constants/platformCatalog'

export type Platform =
  | 'anthropic'
  | 'openai'
  | 'antigravity'
  | 'gemini'
  | 'grok'
  | 'agnes'
  | 'nvidia'
  | 'tokenrhythm'
  | 'tierflow'
  | 'senseaudio'
  | 'kimi'
  | 'zhipu'
  | 'deepseek'
  | 'chatanywhere'
  | 'glm'
  | 'modelscope'
  | 'dashscope'
  | 'minimax'
  | 'volcengine'
  | 'sensenova'
  | 'opencode_go'
  | 'typesafe'
  | 'command_code'
  | 'cline'
  | 'ollama_cloud'
  | 'composite'

// ── Badge (bg + text + border, for inline badges with border) ───────
const BADGE: Record<Platform, string> = {
  anthropic: 'bg-orange-500/10 text-orange-600 border-orange-500/30 dark:text-orange-400',
  openai: 'bg-green-500/10 text-green-600 border-green-500/30 dark:text-green-400',
  antigravity: 'bg-purple-500/10 text-purple-600 border-purple-500/30 dark:text-purple-400',
  gemini: 'bg-blue-500/10 text-blue-600 border-blue-500/30 dark:text-blue-400',
  grok: 'bg-zinc-800/10 text-zinc-800 border-zinc-800/30 dark:bg-zinc-500/10 dark:text-zinc-200 dark:border-zinc-500/30',
  agnes: 'bg-cyan-500/10 text-cyan-700 border-cyan-500/30 dark:text-cyan-300',
  nvidia: 'bg-lime-500/10 text-lime-700 border-lime-500/30 dark:text-lime-300',
  tokenrhythm: 'bg-teal-500/10 text-teal-700 border-teal-500/30 dark:text-teal-300',
  tierflow: 'bg-cyan-500/10 text-cyan-700 border-cyan-500/30 dark:text-cyan-300',
  senseaudio: 'bg-emerald-500/10 text-emerald-700 border-emerald-500/30 dark:text-emerald-300',
  kimi: 'bg-sky-500/10 text-sky-700 border-sky-500/30 dark:text-sky-300',
  zhipu: 'bg-indigo-500/10 text-indigo-600 border-indigo-500/30 dark:text-indigo-400',
  deepseek: 'bg-indigo-500/10 text-indigo-700 border-indigo-500/30 dark:text-indigo-300',
  chatanywhere: 'bg-violet-500/10 text-violet-700 border-violet-500/30 dark:text-violet-300',
  glm: 'bg-rose-500/10 text-rose-700 border-rose-500/30 dark:text-rose-300',
  modelscope: 'bg-sky-500/10 text-sky-700 border-sky-500/30 dark:text-sky-300',
  dashscope: 'bg-orange-500/10 text-orange-700 border-orange-500/30 dark:text-orange-300',
  minimax: 'bg-blue-500/10 text-blue-700 border-blue-500/30 dark:text-blue-300',
  volcengine: 'bg-red-500/10 text-red-700 border-red-500/30 dark:text-red-300',
  sensenova: 'bg-fuchsia-500/10 text-fuchsia-700 border-fuchsia-500/30 dark:text-fuchsia-300',
  opencode_go: 'bg-amber-500/10 text-amber-700 border-amber-500/30 dark:text-amber-300',
  typesafe: 'bg-sky-500/10 text-sky-700 border-sky-500/30 dark:text-sky-300',
  composite: 'bg-cyan-500/10 text-cyan-700 border-cyan-500/30 dark:text-cyan-300',
  command_code: 'bg-neutral-500/10 text-neutral-700 border-neutral-500/30 dark:text-neutral-300',
  cline: 'bg-violet-500/10 text-violet-600 border-violet-500/30 dark:text-violet-400',
  ollama_cloud: 'bg-stone-500/10 text-stone-600 border-stone-500/30 dark:text-stone-300',
}
const BADGE_DEFAULT = 'bg-slate-500/10 text-slate-600 border-slate-500/30 dark:text-slate-400'

// ── Light badge (softer bg, no border) ──────────────────────────────
const BADGE_LIGHT: Record<Platform, string> = {
  anthropic: 'bg-orange-500/10 text-orange-600 dark:bg-orange-500/10 dark:text-orange-300',
  openai: 'bg-green-500/10 text-green-600 dark:bg-green-500/10 dark:text-green-300',
  antigravity: 'bg-purple-500/10 text-purple-600 dark:bg-purple-500/10 dark:text-purple-300',
  gemini: 'bg-blue-500/10 text-blue-600 dark:bg-blue-500/10 dark:text-blue-300',
  grok: 'bg-zinc-800/10 text-zinc-800 dark:bg-zinc-500/10 dark:text-zinc-200',
  agnes: 'bg-cyan-500/10 text-cyan-700 dark:bg-cyan-500/10 dark:text-cyan-300',
  nvidia: 'bg-lime-500/10 text-lime-700 dark:bg-lime-500/10 dark:text-lime-300',
  tokenrhythm: 'bg-teal-500/10 text-teal-700 dark:bg-teal-500/10 dark:text-teal-300',
  tierflow: 'bg-cyan-500/10 text-cyan-700 dark:bg-cyan-500/10 dark:text-cyan-300',
  senseaudio: 'bg-emerald-500/10 text-emerald-700 dark:bg-emerald-500/10 dark:text-emerald-300',
  kimi: 'bg-sky-500/10 text-sky-700 dark:bg-sky-500/10 dark:text-sky-300',
  zhipu: 'bg-indigo-500/10 text-indigo-600 dark:bg-indigo-500/10 dark:text-indigo-300',
  deepseek: 'bg-indigo-500/10 text-indigo-700 dark:bg-indigo-500/10 dark:text-indigo-300',
  chatanywhere: 'bg-violet-500/10 text-violet-700 dark:bg-violet-500/10 dark:text-violet-300',
  glm: 'bg-rose-500/10 text-rose-700 dark:bg-rose-500/10 dark:text-rose-300',
  modelscope: 'bg-sky-500/10 text-sky-700 dark:bg-sky-500/10 dark:text-sky-300',
  dashscope: 'bg-orange-500/10 text-orange-700 dark:bg-orange-500/10 dark:text-orange-300',
  minimax: 'bg-blue-500/10 text-blue-700 dark:bg-blue-500/10 dark:text-blue-300',
  volcengine: 'bg-red-500/10 text-red-700 dark:bg-red-500/10 dark:text-red-300',
  sensenova: 'bg-fuchsia-500/10 text-fuchsia-700 dark:bg-fuchsia-500/10 dark:text-fuchsia-300',
  opencode_go: 'bg-amber-500/10 text-amber-700 dark:bg-amber-500/10 dark:text-amber-300',
  typesafe: 'bg-sky-500/10 text-sky-700 dark:bg-sky-500/10 dark:text-sky-300',
  composite: 'bg-cyan-500/10 text-cyan-700 dark:bg-cyan-500/10 dark:text-cyan-300',
  command_code: 'bg-neutral-500/10 text-neutral-700 dark:bg-neutral-500/10 dark:text-neutral-300',
  cline: 'bg-violet-500/10 text-violet-600 dark:bg-violet-500/10 dark:text-violet-300',
  ollama_cloud: 'bg-stone-500/10 text-stone-600 dark:bg-stone-500/10 dark:text-stone-300',
}

// ── Border ──────────────────────────────────────────────────────────
const BORDER: Record<Platform, string> = {
  anthropic: 'border-orange-500/20 dark:border-orange-500/20',
  openai: 'border-green-500/20 dark:border-green-500/20',
  antigravity: 'border-purple-500/20 dark:border-purple-500/20',
  gemini: 'border-blue-500/20 dark:border-blue-500/20',
  grok: 'border-zinc-800/20 dark:border-zinc-500/20',
  agnes: 'border-cyan-500/20 dark:border-cyan-500/20',
  nvidia: 'border-lime-500/20 dark:border-lime-500/20',
  tokenrhythm: 'border-teal-500/20 dark:border-teal-500/20',
  tierflow: 'border-cyan-500/20 dark:border-cyan-500/20',
  senseaudio: 'border-emerald-500/20 dark:border-emerald-500/20',
  kimi: 'border-sky-500/20 dark:border-sky-500/20',
  zhipu: 'border-indigo-500/20 dark:border-indigo-500/20',
  deepseek: 'border-indigo-500/20 dark:border-indigo-500/20',
  chatanywhere: 'border-violet-500/20 dark:border-violet-500/20',
  glm: 'border-rose-500/20 dark:border-rose-500/20',
  modelscope: 'border-sky-500/20 dark:border-sky-500/20',
  dashscope: 'border-orange-500/20 dark:border-orange-500/20',
  minimax: 'border-blue-500/20 dark:border-blue-500/20',
  volcengine: 'border-red-500/20 dark:border-red-500/20',
  sensenova: 'border-fuchsia-500/20 dark:border-fuchsia-500/20',
  opencode_go: 'border-amber-500/20 dark:border-amber-500/20',
  typesafe: 'border-sky-500/20 dark:border-sky-500/20',
  composite: 'border-cyan-500/20 dark:border-cyan-500/20',
  command_code: 'border-neutral-500/20 dark:border-neutral-500/20',
  cline: 'border-violet-500/20 dark:border-violet-500/20',
  ollama_cloud: 'border-stone-500/20 dark:border-stone-500/20',
}
const BORDER_DEFAULT = 'border-gray-200 dark:border-dark-700'

// ── Border strong (higher-contrast platform tint, e.g. plaza group cards) ──
const BORDER_STRONG: Record<Platform, string> = {
  anthropic: 'border-orange-500/35 dark:border-orange-500/30',
  openai: 'border-green-500/35 dark:border-green-500/30',
  antigravity: 'border-purple-500/35 dark:border-purple-500/30',
  gemini: 'border-blue-500/35 dark:border-blue-500/30',
  grok: 'border-zinc-800/35 dark:border-zinc-500/35',
  agnes: 'border-cyan-500/35 dark:border-cyan-500/30',
  nvidia: 'border-lime-500/35 dark:border-lime-500/30',
  tokenrhythm: 'border-teal-500/35 dark:border-teal-500/30',
  tierflow: 'border-cyan-500/35 dark:border-cyan-500/30',
  senseaudio: 'border-emerald-500/35 dark:border-emerald-500/30',
  kimi: 'border-sky-500/35 dark:border-sky-500/30',
  zhipu: 'border-indigo-500/35 dark:border-indigo-500/30',
  deepseek: 'border-indigo-500/35 dark:border-indigo-500/30',
  chatanywhere: 'border-violet-500/35 dark:border-violet-500/30',
  glm: 'border-rose-500/35 dark:border-rose-500/30',
  modelscope: 'border-sky-500/35 dark:border-sky-500/30',
  dashscope: 'border-orange-500/35 dark:border-orange-500/30',
  minimax: 'border-blue-500/35 dark:border-blue-500/30',
  volcengine: 'border-red-500/35 dark:border-red-500/30',
  sensenova: 'border-fuchsia-500/35 dark:border-fuchsia-500/30',
  opencode_go: 'border-amber-500/35 dark:border-amber-500/30',
  typesafe: 'border-sky-500/35 dark:border-sky-500/30',
  composite: 'border-cyan-500/35 dark:border-cyan-500/30',
  command_code: 'border-neutral-500/35 dark:border-neutral-500/30',
  cline: 'border-violet-500/35 dark:border-violet-500/30',
  ollama_cloud: 'border-stone-500/35 dark:border-stone-500/30',
}
const BORDER_STRONG_DEFAULT = 'border-gray-300 dark:border-dark-600'

// ── Accent (single raw color per platform; consumers derive washes/tints
//    from it via CSS color-mix, e.g. plaza paid-price zone) ──
const ACCENT: Record<Platform, string> = {
  anthropic: '#f97316', // orange-500
  openai: '#22c55e', // green-500
  antigravity: '#a855f7', // purple-500
  gemini: '#3b82f6', // blue-500
  grok: '#71717a', // zinc-500
  agnes: '#0891b2', // cyan-600
  nvidia: '#76b900', // NVIDIA green
  tokenrhythm: '#0d9488', // teal-600
  tierflow: '#0891b2', // cyan-600
  senseaudio: '#059669', // emerald-600
  kimi: '#0284c7', // sky-600
  zhipu: '#6366f1', // indigo-500
  deepseek: '#4f46e5', // indigo-600
  chatanywhere: '#7c3aed', // violet-600
  glm: '#e11d48', // rose-600
  modelscope: '#0284c7', // sky-600
  dashscope: '#ea580c', // orange-600
  minimax: '#2563eb', // blue-600
  volcengine: '#dc2626', // red-600
  sensenova: '#c026d3', // fuchsia-600
  opencode_go: '#f59e0b', // amber-500
  typesafe: '#0ea5e9', // sky-500
  composite: '#06b6d4', // cyan-500
  command_code: '#737373', // neutral-500
  cline: '#8b5cf6', // violet-500（Cline 品牌紫 #9F58FA）
  ollama_cloud: '#78716c', // stone-500
}
const ACCENT_DEFAULT = '#14b8a6' // primary-500 (teal)

// ── Accent bar (gradient) ───────────────────────────────────────────
const ACCENT_BAR: Record<Platform, string> = {
  anthropic: 'bg-gradient-to-r from-orange-400 to-orange-500',
  openai: 'bg-gradient-to-r from-emerald-400 to-emerald-500',
  antigravity: 'bg-gradient-to-r from-purple-400 to-purple-500',
  gemini: 'bg-gradient-to-r from-blue-400 to-blue-500',
  grok: 'bg-gradient-to-r from-zinc-700 to-zinc-900',
  agnes: 'bg-gradient-to-r from-cyan-500 to-teal-600',
  nvidia: 'bg-gradient-to-r from-lime-500 to-green-600',
  tokenrhythm: 'bg-gradient-to-r from-teal-500 to-emerald-600',
  tierflow: 'bg-gradient-to-r from-cyan-500 to-sky-600',
  senseaudio: 'bg-gradient-to-r from-emerald-500 to-teal-600',
  kimi: 'bg-gradient-to-r from-sky-500 to-cyan-600',
  zhipu: 'bg-gradient-to-r from-indigo-400 to-indigo-500',
  deepseek: 'bg-gradient-to-r from-indigo-500 to-blue-600',
  chatanywhere: 'bg-gradient-to-r from-violet-500 to-fuchsia-600',
  glm: 'bg-gradient-to-r from-rose-500 to-pink-600',
  modelscope: 'bg-gradient-to-r from-sky-500 to-cyan-600',
  dashscope: 'bg-gradient-to-r from-orange-500 to-amber-600',
  minimax: 'bg-gradient-to-r from-blue-500 to-indigo-600',
  volcengine: 'bg-gradient-to-r from-red-500 to-orange-600',
  sensenova: 'bg-gradient-to-r from-fuchsia-500 to-pink-600',
  opencode_go: 'bg-gradient-to-r from-amber-400 to-amber-500',
  typesafe: 'bg-gradient-to-r from-sky-400 to-sky-500',
  composite: 'bg-gradient-to-r from-slate-500 to-cyan-500',
  command_code: 'bg-gradient-to-r from-neutral-400 to-neutral-500',
  cline: 'bg-gradient-to-r from-violet-400 to-violet-500',
  ollama_cloud: 'bg-gradient-to-r from-stone-400 to-stone-500',
}
const ACCENT_BAR_DEFAULT = 'bg-gradient-to-r from-primary-400 to-primary-500'

// ── Text (price, icon) ─────────────────────────────────────────────
const TEXT: Record<Platform, string> = {
  anthropic: 'text-orange-600 dark:text-orange-400',
  openai: 'text-emerald-600 dark:text-emerald-400',
  antigravity: 'text-purple-600 dark:text-purple-400',
  gemini: 'text-blue-600 dark:text-blue-400',
  grok: 'text-zinc-800 dark:text-zinc-200',
  agnes: 'text-cyan-700 dark:text-cyan-300',
  nvidia: 'text-lime-700 dark:text-lime-300',
  tokenrhythm: 'text-teal-700 dark:text-teal-300',
  tierflow: 'text-cyan-700 dark:text-cyan-300',
  senseaudio: 'text-emerald-700 dark:text-emerald-300',
  kimi: 'text-sky-700 dark:text-sky-300',
  zhipu: 'text-indigo-600 dark:text-indigo-400',
  deepseek: 'text-indigo-700 dark:text-indigo-300',
  chatanywhere: 'text-violet-700 dark:text-violet-300',
  glm: 'text-rose-700 dark:text-rose-300',
  modelscope: 'text-sky-700 dark:text-sky-300',
  dashscope: 'text-orange-700 dark:text-orange-300',
  minimax: 'text-blue-700 dark:text-blue-300',
  volcengine: 'text-red-700 dark:text-red-300',
  sensenova: 'text-fuchsia-700 dark:text-fuchsia-300',
  opencode_go: 'text-amber-700 dark:text-amber-300',
  typesafe: 'text-sky-700 dark:text-sky-300',
  composite: 'text-cyan-700 dark:text-cyan-300',
  command_code: 'text-neutral-700 dark:text-neutral-300',
  cline: 'text-violet-600 dark:text-violet-400',
  ollama_cloud: 'text-stone-600 dark:text-stone-300',
}
const TEXT_DEFAULT = 'text-primary-600 dark:text-primary-400'

// ── Icon (check mark etc.) ──────────────────────────────────────────
const ICON: Record<Platform, string> = {
  anthropic: 'text-orange-500 dark:text-orange-400',
  openai: 'text-emerald-500 dark:text-emerald-400',
  antigravity: 'text-purple-500 dark:text-purple-400',
  gemini: 'text-blue-500 dark:text-blue-400',
  grok: 'text-zinc-800 dark:text-zinc-200',
  agnes: 'text-cyan-600 dark:text-cyan-300',
  nvidia: 'text-lime-600 dark:text-lime-300',
  tokenrhythm: 'text-teal-600 dark:text-teal-300',
  tierflow: 'text-cyan-600 dark:text-cyan-300',
  senseaudio: 'text-emerald-600 dark:text-emerald-300',
  kimi: 'text-sky-600 dark:text-sky-300',
  zhipu: 'text-indigo-500 dark:text-indigo-400',
  deepseek: 'text-indigo-600 dark:text-indigo-300',
  chatanywhere: 'text-violet-600 dark:text-violet-300',
  glm: 'text-rose-600 dark:text-rose-300',
  modelscope: 'text-sky-600 dark:text-sky-300',
  dashscope: 'text-orange-600 dark:text-orange-300',
  minimax: 'text-blue-600 dark:text-blue-300',
  volcengine: 'text-red-600 dark:text-red-300',
  sensenova: 'text-fuchsia-600 dark:text-fuchsia-300',
  opencode_go: 'text-amber-500 dark:text-amber-300',
  typesafe: 'text-sky-500 dark:text-sky-300',
  composite: 'text-cyan-600 dark:text-cyan-300',
  command_code: 'text-neutral-500 dark:text-neutral-300',
  cline: 'text-violet-500 dark:text-violet-400',
  ollama_cloud: 'text-stone-500 dark:text-stone-300',
}
const ICON_DEFAULT = 'text-primary-500 dark:text-primary-400'

// ── Button (solid bg) ───────────────────────────────────────────────
const BUTTON: Record<Platform, string> = {
  anthropic: 'bg-orange-500 text-white hover:bg-orange-600 active:bg-orange-700 dark:bg-orange-500/80 dark:hover:bg-orange-500',
  openai: 'bg-green-600 text-white hover:bg-green-700 active:bg-green-800 dark:bg-green-600/80 dark:hover:bg-green-600',
  antigravity: 'bg-purple-500 text-white hover:bg-purple-600 active:bg-purple-700 dark:bg-purple-500/80 dark:hover:bg-purple-500',
  gemini: 'bg-blue-500 text-white hover:bg-blue-600 active:bg-blue-700 dark:bg-blue-500/80 dark:hover:bg-blue-500',
  grok: 'bg-zinc-800 text-white hover:bg-zinc-900 active:bg-black dark:bg-zinc-700 dark:hover:bg-zinc-600',
  agnes: 'bg-cyan-700 text-white hover:bg-cyan-800 active:bg-cyan-900 dark:bg-cyan-600 dark:hover:bg-cyan-500',
  nvidia: 'bg-lime-600 text-white hover:bg-lime-700 active:bg-lime-800 dark:bg-lime-600/80 dark:hover:bg-lime-600',
  tokenrhythm: 'bg-teal-600 text-white hover:bg-teal-700 active:bg-teal-800 dark:bg-teal-600/80 dark:hover:bg-teal-600',
  tierflow: 'bg-cyan-600 text-white hover:bg-cyan-700 active:bg-cyan-800 dark:bg-cyan-600/80 dark:hover:bg-cyan-600',
  senseaudio: 'bg-emerald-600 text-white hover:bg-emerald-700 active:bg-emerald-800 dark:bg-emerald-600/80 dark:hover:bg-emerald-600',
  kimi: 'bg-sky-600 text-white hover:bg-sky-700 active:bg-sky-800 dark:bg-sky-600/80 dark:hover:bg-sky-600',
  zhipu: 'bg-indigo-500 text-white hover:bg-indigo-600 active:bg-indigo-700 dark:bg-indigo-500/80 dark:hover:bg-indigo-500',
  deepseek: 'bg-indigo-600 text-white hover:bg-indigo-700 active:bg-indigo-800 dark:bg-indigo-600/80 dark:hover:bg-indigo-600',
  chatanywhere: 'bg-violet-600 text-white hover:bg-violet-700 active:bg-violet-800 dark:bg-violet-600/80 dark:hover:bg-violet-600',
  glm: 'bg-rose-600 text-white hover:bg-rose-700 active:bg-rose-800 dark:bg-rose-600/80 dark:hover:bg-rose-600',
  modelscope: 'bg-sky-600 text-white hover:bg-sky-700 active:bg-sky-800 dark:bg-sky-600/80 dark:hover:bg-sky-600',
  dashscope: 'bg-orange-600 text-white hover:bg-orange-700 active:bg-orange-800 dark:bg-orange-600/80 dark:hover:bg-orange-600',
  minimax: 'bg-blue-600 text-white hover:bg-blue-700 active:bg-blue-800 dark:bg-blue-600/80 dark:hover:bg-blue-600',
  volcengine: 'bg-red-600 text-white hover:bg-red-700 active:bg-red-800 dark:bg-red-600/80 dark:hover:bg-red-600',
  sensenova: 'bg-fuchsia-600 text-white hover:bg-fuchsia-700 active:bg-fuchsia-800 dark:bg-fuchsia-600/80 dark:hover:bg-fuchsia-600',
  opencode_go: 'bg-amber-500 text-white hover:bg-amber-600 active:bg-amber-700 dark:bg-amber-500/80 dark:hover:bg-amber-500',
  typesafe: 'bg-sky-600 text-white hover:bg-sky-700 active:bg-sky-800 dark:bg-sky-600/80 dark:hover:bg-sky-600',
  composite: 'bg-cyan-700 text-white hover:bg-cyan-800 active:bg-cyan-900 dark:bg-cyan-600 dark:hover:bg-cyan-500',
  command_code: 'bg-neutral-500 text-white hover:bg-neutral-600 active:bg-neutral-700 dark:bg-neutral-500/80 dark:hover:bg-neutral-500',
  cline: 'bg-violet-500 text-white hover:bg-violet-600 active:bg-violet-700 dark:bg-violet-500/80 dark:hover:bg-violet-500',
  ollama_cloud: 'bg-stone-600 text-white hover:bg-stone-700 active:bg-stone-800 dark:bg-stone-600/80 dark:hover:bg-stone-600',
}
const BUTTON_DEFAULT = 'bg-primary-500 text-white hover:bg-primary-600 dark:bg-primary-600 dark:hover:bg-primary-500'

// ── Discount badge ──────────────────────────────────────────────────
const DISCOUNT: Record<Platform, string> = {
  anthropic: 'bg-orange-100 text-orange-700 dark:bg-orange-900/40 dark:text-orange-300',
  openai: 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900/40 dark:text-emerald-300',
  antigravity: 'bg-purple-100 text-purple-700 dark:bg-purple-900/40 dark:text-purple-300',
  gemini: 'bg-blue-100 text-blue-700 dark:bg-blue-900/40 dark:text-blue-300',
  grok: 'bg-zinc-100 text-zinc-800 dark:bg-zinc-800 dark:text-zinc-200',
  agnes: 'bg-cyan-100 text-cyan-800 dark:bg-cyan-900/40 dark:text-cyan-300',
  nvidia: 'bg-lime-100 text-lime-800 dark:bg-lime-900/40 dark:text-lime-300',
  tokenrhythm: 'bg-teal-100 text-teal-800 dark:bg-teal-900/40 dark:text-teal-300',
  tierflow: 'bg-cyan-100 text-cyan-800 dark:bg-cyan-900/40 dark:text-cyan-300',
  senseaudio: 'bg-emerald-100 text-emerald-800 dark:bg-emerald-900/40 dark:text-emerald-300',
  kimi: 'bg-sky-100 text-sky-800 dark:bg-sky-900/40 dark:text-sky-300',
  zhipu: 'bg-indigo-100 text-indigo-700 dark:bg-indigo-900/40 dark:text-indigo-300',
  deepseek: 'bg-indigo-100 text-indigo-800 dark:bg-indigo-900/40 dark:text-indigo-300',
  chatanywhere: 'bg-violet-100 text-violet-800 dark:bg-violet-900/40 dark:text-violet-300',
  glm: 'bg-rose-100 text-rose-800 dark:bg-rose-900/40 dark:text-rose-300',
  modelscope: 'bg-sky-100 text-sky-800 dark:bg-sky-900/40 dark:text-sky-300',
  dashscope: 'bg-orange-100 text-orange-800 dark:bg-orange-900/40 dark:text-orange-300',
  minimax: 'bg-blue-100 text-blue-800 dark:bg-blue-900/40 dark:text-blue-300',
  volcengine: 'bg-red-100 text-red-800 dark:bg-red-900/40 dark:text-red-300',
  sensenova: 'bg-fuchsia-100 text-fuchsia-800 dark:bg-fuchsia-900/40 dark:text-fuchsia-300',
  opencode_go: 'bg-amber-100 text-amber-800 dark:bg-amber-900/40 dark:text-amber-300',
  typesafe: 'bg-sky-100 text-sky-800 dark:bg-sky-900/40 dark:text-sky-300',
  composite: 'bg-cyan-100 text-cyan-800 dark:bg-cyan-900/40 dark:text-cyan-300',
  command_code: 'bg-neutral-100 text-neutral-800 dark:bg-neutral-900/40 dark:text-neutral-300',
  cline: 'bg-violet-100 text-violet-700 dark:bg-violet-900/40 dark:text-violet-300',
  ollama_cloud: 'bg-stone-100 text-stone-800 dark:bg-stone-900/40 dark:text-stone-300',
}
const DISCOUNT_DEFAULT = 'bg-red-100 text-red-700 dark:bg-red-900/40 dark:text-red-300'

// ── Header gradient (subscription confirm) ─────────────────────────
const GRADIENT: Record<Platform, string> = {
  anthropic: 'from-orange-500 to-orange-600',
  openai: 'from-emerald-500 to-emerald-600',
  antigravity: 'from-purple-500 to-purple-600',
  gemini: 'from-blue-500 to-blue-600',
  grok: 'from-zinc-700 to-zinc-900',
  agnes: 'from-cyan-600 to-teal-700',
  nvidia: 'from-lime-600 to-green-700',
  tokenrhythm: 'from-teal-600 to-emerald-700',
  tierflow: 'from-cyan-600 to-sky-700',
  senseaudio: 'from-emerald-600 to-teal-700',
  kimi: 'from-sky-600 to-cyan-700',
  zhipu: 'from-indigo-500 to-indigo-600',
  deepseek: 'from-indigo-600 to-blue-700',
  chatanywhere: 'from-violet-600 to-fuchsia-700',
  glm: 'from-rose-600 to-pink-700',
  modelscope: 'from-sky-600 to-cyan-700',
  dashscope: 'from-orange-600 to-amber-700',
  minimax: 'from-blue-600 to-indigo-700',
  volcengine: 'from-red-600 to-orange-700',
  sensenova: 'from-fuchsia-600 to-pink-700',
  opencode_go: 'from-amber-500 to-amber-600',
  typesafe: 'from-sky-500 to-sky-600',
  composite: 'from-slate-600 to-cyan-600',
  command_code: 'from-neutral-500 to-neutral-600',
  cline: 'from-violet-500 to-violet-600',
  ollama_cloud: 'from-stone-600 to-stone-800',
}
const GRADIENT_DEFAULT = 'from-primary-500 to-primary-600'

// ── Header text (light text on gradient bg) ────────────────────────
const GRADIENT_TEXT: Record<Platform, string> = {
  anthropic: 'text-orange-100',
  openai: 'text-emerald-100',
  antigravity: 'text-purple-100',
  gemini: 'text-blue-100',
  grok: 'text-zinc-100',
  agnes: 'text-cyan-100',
  nvidia: 'text-lime-100',
  tokenrhythm: 'text-teal-100',
  tierflow: 'text-cyan-100',
  senseaudio: 'text-emerald-100',
  kimi: 'text-sky-100',
  zhipu: 'text-indigo-100',
  deepseek: 'text-indigo-100',
  chatanywhere: 'text-violet-100',
  glm: 'text-rose-100',
  modelscope: 'text-sky-100',
  dashscope: 'text-orange-100',
  minimax: 'text-blue-100',
  volcengine: 'text-red-100',
  sensenova: 'text-fuchsia-100',
  opencode_go: 'text-amber-100',
  typesafe: 'text-sky-100',
  composite: 'text-cyan-100',
  command_code: 'text-neutral-100',
  cline: 'text-violet-100',
  ollama_cloud: 'text-stone-100',
}
const GRADIENT_TEXT_DEFAULT = 'text-primary-100'

const GRADIENT_SUBTEXT: Record<Platform, string> = {
  anthropic: 'text-orange-200',
  openai: 'text-emerald-200',
  antigravity: 'text-purple-200',
  gemini: 'text-blue-200',
  grok: 'text-zinc-300',
  agnes: 'text-cyan-200',
  nvidia: 'text-lime-200',
  tokenrhythm: 'text-teal-200',
  tierflow: 'text-cyan-200',
  senseaudio: 'text-emerald-200',
  kimi: 'text-sky-200',
  zhipu: 'text-indigo-200',
  deepseek: 'text-indigo-200',
  chatanywhere: 'text-violet-200',
  glm: 'text-rose-200',
  modelscope: 'text-sky-200',
  dashscope: 'text-orange-200',
  minimax: 'text-blue-200',
  volcengine: 'text-red-200',
  sensenova: 'text-fuchsia-200',
  opencode_go: 'text-amber-200',
  typesafe: 'text-sky-200',
  composite: 'text-cyan-200',
  command_code: 'text-neutral-200',
  cline: 'text-violet-200',
  ollama_cloud: 'text-stone-200',
}
const GRADIENT_SUBTEXT_DEFAULT = 'text-primary-200'

// ── Public API ──────────────────────────────────────────────────────

function isPlatform(p: string): p is Platform {
  return (
    p === 'anthropic' ||
    p === 'openai' ||
    p === 'antigravity' ||
    p === 'gemini' ||
    p === 'grok' ||
    p === 'agnes' ||
    p === 'nvidia' ||
    p === 'tokenrhythm' ||
    p === 'tierflow' ||
    p === 'senseaudio' ||
    p === 'kimi' ||
    p === 'zhipu' ||
    p === 'deepseek' ||
    p === 'chatanywhere' ||
    p === 'glm' ||
    p === 'modelscope' ||
    p === 'dashscope' ||
    p === 'minimax' ||
    p === 'volcengine' ||
    p === 'sensenova' ||
    p === 'opencode_go' ||
    p === 'typesafe' ||
    p === 'command_code' ||
    p === 'cline' ||
    p === 'ollama_cloud' ||
    p === 'composite'
  )
}

export function platformBadgeClass(p: string): string {
  return isPlatform(p) ? BADGE[p] : BADGE_DEFAULT
}

export function platformBadgeLightClass(p: string): string {
  return isPlatform(p) ? BADGE_LIGHT[p] : BADGE_DEFAULT
}

export function platformBorderClass(p: string): string {
  return isPlatform(p) ? BORDER[p] : BORDER_DEFAULT
}

export function platformBorderStrongClass(p: string): string {
  return isPlatform(p) ? BORDER_STRONG[p] : BORDER_STRONG_DEFAULT
}

export function platformAccentColor(p: string): string {
  return isPlatform(p) ? ACCENT[p] : ACCENT_DEFAULT
}

export function platformAccentBarClass(p: string): string {
  return isPlatform(p) ? ACCENT_BAR[p] : ACCENT_BAR_DEFAULT
}

export function platformTextClass(p: string): string {
  return isPlatform(p) ? TEXT[p] : TEXT_DEFAULT
}

export function platformIconClass(p: string): string {
  return isPlatform(p) ? ICON[p] : ICON_DEFAULT
}

export function platformButtonClass(p: string): string {
  return isPlatform(p) ? BUTTON[p] : BUTTON_DEFAULT
}

export function platformDiscountClass(p: string): string {
  return isPlatform(p) ? DISCOUNT[p] : DISCOUNT_DEFAULT
}

export function platformGradientClass(p: string): string {
  return isPlatform(p) ? GRADIENT[p] : GRADIENT_DEFAULT
}

export function platformGradientTextClass(p: string): string {
  return isPlatform(p) ? GRADIENT_TEXT[p] : GRADIENT_TEXT_DEFAULT
}

export function platformGradientSubtextClass(p: string): string {
  return isPlatform(p) ? GRADIENT_SUBTEXT[p] : GRADIENT_SUBTEXT_DEFAULT
}

export function platformLabel(p: string): string {
  if (p === 'composite') return 'Composite'
  return getPlatformSpec(p)?.display_name ?? (p || 'API')
}
