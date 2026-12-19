import type {
  VideoPlazaBillingUnit,
  VideoPlazaCapability,
  VideoPlazaConstraintRule,
  VideoPlazaModel,
  VideoPlazaPrice
} from '@/api/modelPlaza'
import { formatPlazaPrice, hasPlazaCurrencyRates, type PlazaPriceDisplay } from '@/utils/plazaCurrency'

export const VIDEO_CAPABILITIES: readonly VideoPlazaCapability[] = [
  'text-to-video',
  'image-to-video',
  'first-last-frame-to-video',
  'reference-to-video'
]

export const VIDEO_CAPABILITY_KEYS: Record<VideoPlazaCapability, 'text' | 'image' | 'frames' | 'reference'> = {
  'text-to-video': 'text',
  'image-to-video': 'image',
  'first-last-frame-to-video': 'frames',
  'reference-to-video': 'reference'
}

const AMOUNT_RE = /^(\d{1,12})(?:\.(\d{1,2})0*)?$/
const WAN_RE = /\bwan/

const VALID_MODES = new Set<string>(VIDEO_CAPABILITIES)
const VALID_UNITS = new Set<string>(['second', 'generation'])

export interface VideoImportKeyLike {
  id?: number | string
  name?: string | null
  key?: string | null
}

export interface BuildVideoVelaiImportParams {
  origin?: string
  baseUrl?: string
  siteName?: string | null
  keyRow?: VideoImportKeyLike | null
  groupName?: string | null
  videoModel?: string | null
}

export interface VideoPriceEstimate {
  base: string
  extra: string
  total: string
  baseCents: bigint
  extraCents: bigint
  totalCents: bigint
  unit: VideoPlazaBillingUnit
}

export interface VideoFilterState {
  family: string
  mode: string
  billingUnit: string
  query: string
}

export interface VideoModeOptions {
  rule: VideoPlazaConstraintRule
  min: number
  max: number
  durations: number[] | undefined
  seconds: number
  ratios: string[]
  allowVideo: boolean
  requireVideo: boolean
}

function hashOriginForImport(origin: string, root: string): string {
  let hash = 0xcbf29ce484222325n
  for (const byte of new TextEncoder().encode(JSON.stringify([origin, root]))) {
    hash = BigInt.asUintN(64, (hash ^ BigInt(byte)) * 0x100000001b3n)
  }
  return hash.toString(16).padStart(16, '0')
}

export function normalizeVideoApiBaseUrl(baseUrl?: string, origin?: string): string {
  const raw = String(baseUrl || origin || '').trim().replace(/\/+$/, '').replace(/\/v1(?:beta)?$/, '')
  return raw ? `${raw}/v1` : '/v1'
}

export function isVideoImportUrlAllowed(baseUrl?: string, origin?: string): URL | null {
  const rawBase = String(baseUrl || origin || '').trim().replace(/\/+$/, '').replace(/\/v1(?:beta)?$/, '')
  let parsed: URL
  try {
    parsed = new URL(rawBase)
  } catch {
    return null
  }
  const host = parsed.hostname.toLowerCase()
  const isLocal = host === 'localhost' || host === '127.0.0.1' || host === '[::1]' || host.endsWith('.local')
  if (parsed.protocol !== 'https:' && !(parsed.protocol === 'http:' && isLocal)) return null
  if (parsed.username || parsed.password || parsed.search || parsed.hash) return null
  return parsed
}

/**
 * Ported from sub2api-jixu/standalone/user/catalog.js:67-100.
 * Strictly validates HTTPS (or local HTTP), strips credentials/query/hash, and
 * emits a velai://import deeplink only on explicit user action.
 */
export function buildVideoVelaiImportLink({
  origin,
  baseUrl,
  siteName,
  keyRow,
  groupName,
  videoModel
}: BuildVideoVelaiImportParams): string | null {
  const parsed = isVideoImportUrlAllowed(baseUrl, origin)
  if (!parsed) return null

  const key = String(keyRow?.key || '').trim()
  if (!key || [...key].some((c) => c.charCodeAt(0) < 32 || c.charCodeAt(0) === 127)) return null

  const root = `${parsed.origin}${parsed.pathname.replace(/\/+$/, '')}`
  const v1 = `${root}/v1`
  const site = String(siteName || '').trim() || parsed.hostname || 'Sub2API'
  const label = String(keyRow?.name || '').trim() || String(groupName || '').trim() || 'Video Key'

  const query = new URLSearchParams({
    source: 'sub2api',
    id: `sub2api-${hashOriginForImport(origin || parsed.origin, root)}-${keyRow?.id ?? '0'}`,
    name: `${label} · ${site}`,
    site,
    kind: 'video',
    platform: 'minimax',
    base_url: v1,
    video: v1,
    video_provider: 'minimax_intl_v2',
    video_protocol: 'v2_query_param_compatible',
    key
  })
  const trimmedModel = String(videoModel || '').trim()
  if (trimmedModel) {
    query.set('video_model', trimmedModel)
  }
  return `velai://import?${query.toString()}`
}

const HEX_HASH_SEGMENT_RE = /\s*[·・]\s*([0-9A-F]{8,12})(?=\s*(?:[·・]|$))/gi

/**
 * Strip opaque trailing/inline hex hash segments (e.g. "HappyWan · 5C2A00BE4E · 按条"
 * -> "HappyWan · 按条") for readable UI display while preserving exact model.id underneath.
 */
export function stripVideoTitleHash(name: string): string {
  const cleaned = String(name || '')
    .replace(HEX_HASH_SEGMENT_RE, '')
    .replace(/\s{2,}/g, ' ')
    .replace(/^[\s·・]+|[\s·・]+$/g, '')
  return cleaned || String(name || '').trim()
}

function summarizeVideoResolutions(resolutions: string[]): string {
  const list = [...new Set((resolutions || []).map((r) => r.trim()).filter(Boolean))]
  if (list.length === 0) return ''
  if (list.length === 1) return list[0]
  const parsed = list.map((r) => {
    const m = /^(\d+)p$/i.exec(r)
    return { raw: r, n: m ? Number(m[1]) : NaN }
  })
  if (parsed.every((p) => Number.isFinite(p.n))) {
    parsed.sort((a, b) => a.n - b.n)
    return `${parsed[0].raw}–${parsed[parsed.length - 1].raw}`
  }
  return list.slice(0, 2).join('/')
}

function shortVideoTag(model: Pick<VideoPlazaModel, 'id' | 'name'>): string {
  const hashMatch = /[·・]\s*([0-9A-F]{8,12})(?=\s*(?:[·・]|$))/i.exec(model.name || '')
  if (hashMatch) return `#${hashMatch[1].slice(0, 4).toUpperCase()}`
  const alnum = String(model.id || '').replace(/[^a-zA-Z0-9]/g, '')
  if (alnum.length >= 4) return `#${alnum.slice(-4).toUpperCase()}`
  return alnum ? `#${alnum.toUpperCase()}` : ''
}

function hashIdHex(id: string): string {
  let hash = 0x811c9dc5
  for (const byte of new TextEncoder().encode(id)) {
    hash ^= byte
    hash = Math.imul(hash, 0x01000193) >>> 0
  }
  return hash.toString(16).padStart(8, '0').toUpperCase()
}

function resolveUniqueTags(bucket: VideoPlazaModel[]): Map<string, string> {
  const rawById = new Map<string, string>()
  const counts = new Map<string, number>()
  for (const m of bucket) {
    const tag = shortVideoTag(m)
    rawById.set(m.id, tag)
    counts.set(tag, (counts.get(tag) ?? 0) + 1)
  }

  const resolved = new Map<string, string>()
  const colliding = bucket.filter((m) => (counts.get(rawById.get(m.id)!) ?? 0) > 1)
  for (const m of bucket) {
    const tag = rawById.get(m.id)!
    if ((counts.get(tag) ?? 0) <= 1) resolved.set(m.id, tag)
  }
  if (colliding.length > 0) {
    // Disambiguate colliding suffixes (e.g. happywan-720p-clip vs ms-happywan-720p-clip)
    // using shortest collision-free FNV-1a hex hash prefix of the full model ID.
    let width = 4
    while (width <= 8) {
      const seen = new Set<string>()
      let unique = true
      for (const m of colliding) {
        const candidate = `#${hashIdHex(m.id).slice(0, width)}`
        if (seen.has(candidate)) {
          unique = false
          break
        }
        seen.add(candidate)
      }
      if (unique || width === 8) {
        for (const m of colliding) {
          resolved.set(m.id, `#${hashIdHex(m.id).slice(0, width)}`)
        }
        break
      }
      width += 2
    }
  }
  return resolved
}

/**
 * Collision-aware display title builder for live video catalogs.
 * - Unique stripped title -> stays clean verbatim.
 * - Colliding stripped titles -> disambiguated by resolution summary (e.g. 720p, 480p–1080p).
 * - Still colliding -> adds compact 4-char tag (#5C2A), escalating to FNV-1a ID hash on suffix collisions.
 */
export function buildVideoDisplayTitleMap(models: VideoPlazaModel[]): Map<string, string> {
  const byStripped = new Map<string, VideoPlazaModel[]>()
  for (const m of models) {
    const stripped = stripVideoTitleHash(m.name)
    const bucket = byStripped.get(stripped)
    if (bucket) bucket.push(m)
    else byStripped.set(stripped, [m])
  }

  const result = new Map<string, string>()
  for (const [stripped, bucket] of byStripped) {
    if (bucket.length === 1) {
      result.set(bucket[0].id, stripped)
      continue
    }
    const withRes = new Map<string, VideoPlazaModel[]>()
    for (const m of bucket) {
      const resLabel = summarizeVideoResolutions(m.resolutions)
      const candidate = resLabel ? `${stripped} · ${resLabel}` : stripped
      const group = withRes.get(candidate)
      if (group) group.push(m)
      else withRes.set(candidate, [m])
    }
    for (const [candidate, resBucket] of withRes) {
      if (resBucket.length === 1) {
        result.set(resBucket[0].id, candidate)
      } else {
        const uniqueTags = resolveUniqueTags(resBucket)
        for (const m of resBucket) {
          const tag = uniqueTags.get(m.id) || ''
          result.set(m.id, tag ? `${candidate} · ${tag}` : candidate)
        }
      }
    }
  }
  return result
}

/** Integer cent-unit scaling (0.01 wallet units) to avoid floating-point drift. */
export function scaleCentAmount(amount: string | null | undefined): bigint | null {
  if (typeof amount !== 'string') return null
  const match = AMOUNT_RE.exec(amount.trim())
  if (!match) return null
  return BigInt(match[1] + (match[2] || '').padEnd(2, '0'))
}

export function formatCentAmount(value: bigint): string {
  const digits = value.toString().padStart(3, '0')
  return `${digits.slice(0, -2)}.${digits.slice(-2)}`.replace(/\.?0+$/, '')
}

export function getVideoBasePriceRows(model: VideoPlazaModel): VideoPlazaPrice[] {
  const resolutions = Array.isArray(model.resolutions) ? model.resolutions : []
  const capabilities = Array.isArray(model.capabilities) ? model.capabilities : []
  return (model.prices || []).filter((p) => {
    const cents = scaleCentAmount(p.amount)
    return (
      capabilities.includes(p.mode as VideoPlazaCapability) &&
      VALID_MODES.has(p.mode) &&
      resolutions.includes(p.resolution) &&
      p.unit === model.billing_unit &&
      VALID_UNITS.has(p.unit) &&
      cents !== null &&
      cents > 0n
    )
  })
}

export function getVideoStartingPrice(
  model: VideoPlazaModel
): { amount: string; unit: VideoPlazaBillingUnit } | null {
  let minVal: bigint | null = null
  let minUnit: VideoPlazaBillingUnit | null = null
  for (const row of getVideoBasePriceRows(model)) {
    const val = scaleCentAmount(row.amount)
    if (val !== null && (minVal === null || val < minVal)) {
      minVal = val
      minUnit = row.unit
    }
  }
  if (minVal !== null && minUnit !== null) {
    return { amount: formatCentAmount(minVal), unit: minUnit }
  }
  const fallback = scaleCentAmount(model.starting_price)
  if (fallback !== null && fallback > 0n && VALID_UNITS.has(model.billing_unit)) {
    return { amount: formatCentAmount(fallback), unit: model.billing_unit }
  }
  return null
}

/**
 * Display a wallet-denominated decimal amount respecting site USD/CNY display settings.
 * Falls back cleanly to native wallet units when conversion settings are absent.
 */
export function formatVideoAmount(amountStr: string | null | undefined, priceDisplay?: PlazaPriceDisplay): string {
  const cents = scaleCentAmount(amountStr)
  if (cents === null) return '-'
  const numeric = Number(cents) / 100
  if (priceDisplay && hasPlazaCurrencyRates(priceDisplay.usdToCny, priceDisplay.settings)) {
    return formatPlazaPrice(numeric, 1, 'credit', priceDisplay)
  }
  return formatCentAmount(cents)
}

export function estimateVideoPrice(
  model: VideoPlazaModel,
  mode: VideoPlazaCapability,
  resolution: string,
  seconds: number,
  reference = 0
): VideoPriceEstimate | null {
  const rows = getVideoBasePriceRows(model).filter((p) => p.mode === mode && p.resolution === resolution)
  if (
    rows.length !== 1 ||
    !Number.isSafeInteger(seconds) ||
    seconds < 1 ||
    !Number.isSafeInteger(reference) ||
    reference < 0
  ) {
    return null
  }
  const row = rows[0]
  const unitCents = scaleCentAmount(row.amount)
  if (unitCents === null) return null
  const baseCents = unitCents * BigInt(row.unit === 'second' ? seconds : 1)
  let extraCents = 0n

  if (mode === 'reference-to-video' && reference > 0) {
    const fees = (model.prices || []).filter((p) => p.mode === 'reference-surcharge')
    if (fees.length > 0 || model.charge_reference_duration) {
      const match = fees.filter((p) => p.resolution === resolution)
      if (match.length !== 1 || !VALID_UNITS.has(match[0].unit)) return null
      const feeCents = scaleCentAmount(match[0].amount)
      if (feeCents === null) return null
      extraCents = feeCents * BigInt(match[0].unit === 'second' ? reference : 1)
    }
  }

  return {
    base: formatCentAmount(baseCents),
    extra: formatCentAmount(extraCents),
    total: formatCentAmount(baseCents + extraCents),
    baseCents,
    extraCents,
    totalCents: baseCents + extraCents,
    unit: row.unit
  }
}

export function getVideoOptionsFor(
  model: VideoPlazaModel,
  mode: VideoPlazaCapability,
  resolution: string
): VideoModeOptions {
  const root: VideoPlazaConstraintRule = model.constraints?.[mode] ?? {}
  const rule: VideoPlazaConstraintRule = { ...root, ...root.byResolution?.[resolution] }
  const min = Math.max(1, rule.minimumDurationSeconds || 1)
  const max = Math.min(3600, rule.maximumDurationSeconds || 3600)
  const durations = rule.supportedDurationSeconds?.filter(
    (n) => Number.isInteger(n) && n >= min && n <= max
  )
  const seconds = durations && durations.length > 0 ? durations[0] : Math.min(max, Math.max(min, 5))
  const ratios = rule.supportedAspectRatios || []
  const allowVideo = mode === 'reference-to-video' && rule.maximumVideoCount !== 0
  const requireVideo =
    allowVideo && ((rule.minimumVideoCount ?? 0) > 0 || rule.maximumImageCount === 0)
  return { rule, min, max, durations: durations && durations.length > 0 ? durations : undefined, seconds, ratios, allowVideo, requireVideo }
}

export function buildVideoRequestTemplate(
  model: VideoPlazaModel,
  mode: VideoPlazaCapability,
  resolution: string,
  seconds: number,
  aspect: string,
  reference = 0,
  promptText = 'A serene sunrise over coastal cliffs, slow cinematic camera movement'
): string | null {
  const { rule, min, max, durations, ratios, allowVideo, requireVideo } = getVideoOptionsFor(
    model,
    mode,
    resolution
  )
  if (
    !model.capabilities.includes(mode) ||
    !model.resolutions.includes(resolution) ||
    !Number.isInteger(seconds) ||
    seconds < min ||
    seconds > max ||
    (durations && !durations.includes(seconds)) ||
    (ratios.length > 0 && aspect !== '' && !ratios.includes(aspect))
  ) {
    return null
  }
  if (
    !Number.isSafeInteger(reference) ||
    reference < 0 ||
    (requireVideo && !reference) ||
    (!allowVideo && reference > 0)
  ) {
    return null
  }

  const videos = reference > 0 ? Math.max(1, rule.minimumVideoCount || 0) : 0
  const images =
    mode === 'first-last-frame-to-video'
      ? 2
      : mode === 'image-to-video' || (mode === 'reference-to-video' && videos === 0)
        ? Math.max(1, rule.minimumImageCount || 0)
        : mode === 'reference-to-video'
          ? rule.minimumImageCount || 0
          : 0

  if (videos + images > 16) return null
  if (rule.minimumVideoCount !== undefined && videos < rule.minimumVideoCount) return null
  if (rule.maximumVideoCount !== undefined && videos > rule.maximumVideoCount) return null
  if (rule.minimumImageCount !== undefined && images < rule.minimumImageCount) return null
  if (rule.maximumImageCount !== undefined && images > rule.maximumImageCount) return null

  const maxPrompt = model.prompt_max_length && model.prompt_max_length > 0 ? model.prompt_max_length : undefined
  const body: Record<string, unknown> = {
    model: model.id,
    prompt: maxPrompt ? promptText.slice(0, maxPrompt) : promptText,
    mode,
    resolution,
    seconds
  }
  if (aspect) body.aspect_ratio = aspect
  if (mode === 'first-last-frame-to-video') {
    body.first_frame = 'https://example.com/first.jpg'
    body.last_frame = 'https://example.com/last.jpg'
  } else if (images > 0) {
    body.images = Array.from({ length: images }, (_, i) => `https://example.com/image-${i + 1}.jpg`)
  }
  if (videos > 0) {
    body.videos = Array.from({ length: videos }, (_, i) => `https://example.com/video-${i + 1}.mp4`)
  }
  return JSON.stringify(body, null, 2)
}

export function matchesVideoFilter(model: VideoPlazaModel, filter: VideoFilterState): boolean {
  if (filter.family && model.family !== filter.family) return false
  if (filter.mode && !model.capabilities.includes(filter.mode as VideoPlazaCapability)) return false
  if (filter.billingUnit && model.billing_unit !== filter.billingUnit) return false
  const trimmed = filter.query.trim().toLowerCase()
  if (!trimmed) return true
  const haystack = [model.name, model.id, model.family, model.description || ''].join(' ').toLowerCase()
  return trimmed.split(/\s+/).every((term) => (term === 'wan' ? WAN_RE.test(haystack) : haystack.includes(term)))
}

export function buildVideoQuoteCurl(baseUrl: string, payloadJson: string, apiKeyPlaceholder = '$API_KEY'): string {
  const v1 = normalizeVideoApiBaseUrl(baseUrl)
  return `curl -X POST "${v1}/quote" \\\n  -H "Authorization: Bearer ${apiKeyPlaceholder}" \\\n  -H "Content-Type: application/json" \\\n  -d '${payloadJson}'`
}

export function buildVideoCreateCurl(baseUrl: string, payloadJson: string, apiKeyPlaceholder = '$API_KEY'): string {
  const v1 = normalizeVideoApiBaseUrl(baseUrl)
  return `curl -X POST "${v1}/videos" \\\n  -H "Authorization: Bearer ${apiKeyPlaceholder}" \\\n  -H "Content-Type: application/json" \\\n  -H "Idempotency-Key: $(uuidgen)" \\\n  -d '${payloadJson}'`
}

export function buildVideoPythonSnippet(baseUrl: string, payloadJson: string, apiKeyPlaceholder = 'YOUR_API_KEY'): string {
  const v1 = normalizeVideoApiBaseUrl(baseUrl)
  return `import os, uuid, requests\n\nBASE_URL = "${v1}"\nHEADERS = {\n    "Authorization": f"Bearer {os.getenv('API_KEY', '${apiKeyPlaceholder}')}",\n    "Content-Type": "application/json",\n}\n\npayload = ${payloadJson.replace(/\btrue\b/g, 'True').replace(/\bfalse\b/g, 'False').replace(/\bnull\b/g, 'None')}\n\nquote = requests.post(f"{BASE_URL}/quote", headers=HEADERS, json=payload, timeout=30).json()\nprint("Quote:", quote)\n\njob = requests.post(\n    f"{BASE_URL}/videos",\n    headers={**HEADERS, "Idempotency-Key": str(uuid.uuid4())},\n    json=payload,\n    timeout=60,\n).json()\nprint("Created:", job)`
}
