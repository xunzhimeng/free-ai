import { describe, expect, it } from 'vitest'
import type { VideoPlazaModel } from '@/api/modelPlaza'
import {
  buildVideoDisplayTitleMap,
  buildVideoRequestTemplate,
  buildVideoVelaiImportLink,
  estimateVideoPrice,
  getVideoOptionsFor,
  getVideoStartingPrice,
  matchesVideoFilter,
  stripVideoTitleHash
} from '../videoImport'

const sampleModel: VideoPlazaModel = {
  id: 'demo-ref-model',
  name: 'Demo Reference Video',
  family: 'DemoFamily',
  description: 'Multi-mode video model',
  capabilities: ['text-to-video', 'first-last-frame-to-video', 'reference-to-video'],
  billing_unit: 'second',
  resolutions: ['720p', '1080p'],
  prompt_max_length: 40,
  constraints: {
    'text-to-video': {
      supportedAspectRatios: ['16:9', '9:16'],
      supportedDurationSeconds: [4, 8],
      byResolution: {
        '1080p': { supportedDurationSeconds: [5] }
      }
    },
    'first-last-frame-to-video': {
      minimumDurationSeconds: 2,
      maximumDurationSeconds: 8
    },
    'reference-to-video': {
      minimumDurationSeconds: 2,
      maximumDurationSeconds: 10,
      minimumVideoCount: 1,
      maximumVideoCount: 2,
      maximumImageCount: 3
    }
  },
  prices: [
    { mode: 'text-to-video', resolution: '720p', amount: '0.34', unit: 'second' },
    { mode: 'text-to-video', resolution: '1080p', amount: '0.68', unit: 'second' },
    { mode: 'reference-to-video', resolution: '720p', amount: '0.40', unit: 'second' },
    { mode: 'reference-surcharge', resolution: '720p', amount: '0.17', unit: 'second' }
  ],
  charge_reference_duration: true
}

describe('videoImport utilities', () => {
  it('computes exact BigInt cent-unit estimates including reference surcharges', () => {
    expect(getVideoStartingPrice(sampleModel)).toEqual({ amount: '0.34', unit: 'second' })
    expect(estimateVideoPrice(sampleModel, 'text-to-video', '720p', 3)).toMatchObject({
      base: '1.02',
      extra: '0',
      total: '1.02',
      unit: 'second'
    })
    expect(estimateVideoPrice(sampleModel, 'reference-to-video', '720p', 5, 3)).toMatchObject({
      base: '2',
      extra: '0.51',
      total: '2.51'
    })
    expect(estimateVideoPrice(sampleModel, 'reference-to-video', '1080p', 5, 3)).toBeNull()
  })

  it('merges byResolution constraints and builds valid request templates', () => {
    expect(getVideoOptionsFor(sampleModel, 'text-to-video', '1080p').durations).toEqual([5])
    const json = buildVideoRequestTemplate(sampleModel, 'text-to-video', '1080p', 5, '16:9', 0, 'x'.repeat(100))
    expect(json).not.toBeNull()
    const parsed = JSON.parse(json!)
    expect(parsed.prompt).toHaveLength(40)
    expect(parsed.aspect_ratio).toBe('16:9')
    expect(buildVideoRequestTemplate(sampleModel, 'reference-to-video', '720p', 5, '', 0)).toBeNull()
    const refJson = JSON.parse(buildVideoRequestTemplate(sampleModel, 'reference-to-video', '720p', 5, '', 3)!)
    expect(refJson.videos).toHaveLength(1)
    const flfJson = JSON.parse(buildVideoRequestTemplate(sampleModel, 'first-last-frame-to-video', '720p', 4, '')!)
    expect(flfJson.first_frame).toBeTruthy()
    expect(flfJson.last_frame).toBeTruthy()
  })

  it('builds strictly validated velai://import links only for HTTPS or local HTTP', () => {
    const link = buildVideoVelaiImportLink({
      origin: 'https://ai.example.com',
      baseUrl: 'https://ai.example.com/v1/',
      siteName: 'Demo Site',
      keyRow: { id: 7, name: 'Video Key', key: 'sk-test-secret' },
      videoModel: 'demo-ref-model'
    })
    expect(link).not.toBeNull()
    const parsed = new URL(link!)
    expect(parsed.protocol).toBe('velai:')
    expect(parsed.searchParams.get('base_url')).toBe('https://ai.example.com/v1')
    expect(parsed.searchParams.get('video_model')).toBe('demo-ref-model')
    expect(parsed.searchParams.get('id')).toMatch(/^sub2api-[0-9a-f]{16}-7$/)

    expect(buildVideoVelaiImportLink({ baseUrl: 'http://remote.example.com', keyRow: { key: 'sk-1' } })).toBeNull()
    expect(buildVideoVelaiImportLink({ baseUrl: 'http://localhost:8080', keyRow: { key: 'sk-1' } })).toMatch(/^velai:\/\/import\?/)
    expect(buildVideoVelaiImportLink({ baseUrl: 'https://user:pass@ai.example.com', keyRow: { key: 'sk-1' } })).toBeNull()
  })

  it('filters video queries with wan word boundary semantics', () => {
    const other: VideoPlazaModel = { ...sampleModel, id: 'swan-model', name: 'Swan Clips', family: 'Other' }
    const wan: VideoPlazaModel = { ...sampleModel, id: 'wan-3', name: 'Wan 3', family: 'Wan' }
    expect(matchesVideoFilter(other, { family: '', mode: '', billingUnit: '', query: 'wan' })).toBe(false)
    expect(matchesVideoFilter(wan, { family: '', mode: '', billingUnit: '', query: 'wan' })).toBe(true)
  })

  it('strips opaque hex hash segments from video display titles', () => {
    expect(stripVideoTitleHash('SampleModel · 5C2A00BE4E · Per video')).toBe('SampleModel · Per video')
    expect(stripVideoTitleHash('Clean Title · Auto')).toBe('Clean Title · Auto')
    expect(stripVideoTitleHash('ModelName · 1A2B3C4D5E')).toBe('ModelName')
  })

  it('disambiguates colliding video display titles using resolution then short tag', () => {
    const models: VideoPlazaModel[] = [
      { ...sampleModel, id: 'uniq-1', name: 'Unique · AABBCCDD11 · 按条', resolutions: ['720p'] },
      { ...sampleModel, id: 'hw-720', name: 'Series · 5C2A00BE4E · 按条', resolutions: ['720p'] },
      { ...sampleModel, id: 'hw-multi', name: 'Series · 9F1B2C3D4E · 按条', resolutions: ['1080p', '480p'] },
      { ...sampleModel, id: 'hw-dup-a', name: 'Dup · 1111AAAA99 · 按秒', resolutions: ['720p'] },
      { ...sampleModel, id: 'hw-dup-b', name: 'Dup · 2222BBBB88 · 按秒', resolutions: ['720p'] }
    ]
    const titles = buildVideoDisplayTitleMap(models)
    expect(titles.get('uniq-1')).toBe('Unique · 按条')
    expect(titles.get('hw-720')).toBe('Series · 按条 · 720p')
    expect(titles.get('hw-multi')).toBe('Series · 按条 · 480p–1080p')
    expect(titles.get('hw-dup-a')).toBe('Dup · 按秒 · 720p · #1111')
    expect(titles.get('hw-dup-b')).toBe('Dup · 按秒 · 720p · #2222')

    const clipTitles = buildVideoDisplayTitleMap([
      { ...sampleModel, id: 'happywan-720p-clip', name: 'HappyWan · 按条', resolutions: ['720p'] },
      { ...sampleModel, id: 'ms-happywan-720p-clip', name: 'HappyWan · 按条', resolutions: ['720p'] }
    ])
    const a = clipTitles.get('happywan-720p-clip')!
    const b = clipTitles.get('ms-happywan-720p-clip')!
    expect(a).not.toBe(b)
    expect(a).not.toContain('#CLIP')
    expect(b).not.toContain('#CLIP')
  })
})
