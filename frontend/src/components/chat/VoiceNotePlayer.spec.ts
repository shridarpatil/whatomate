// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, type App } from 'vue'
import { createI18n } from 'vue-i18n'
import VoiceNotePlayer from './VoiceNotePlayer.vue'

let app: App

// happy-dom has no media playback: drive the element the way a browser would.
beforeEach(() => {
  vi.spyOn(HTMLMediaElement.prototype, 'play').mockImplementation(function (this: HTMLMediaElement) {
    Object.defineProperty(this, 'paused', { value: false, configurable: true })
    this.dispatchEvent(new Event('play'))
    return Promise.resolve()
  })
  vi.spyOn(HTMLMediaElement.prototype, 'pause').mockImplementation(function (this: HTMLMediaElement) {
    Object.defineProperty(this, 'paused', { value: true, configurable: true })
    this.dispatchEvent(new Event('pause'))
  })
})

afterEach(() => {
  app?.unmount()
  document.body.innerHTML = ''
  vi.restoreAllMocks()
})

function mount(count = 1) {
  app = createApp(defineComponent({
    render: () => h('div', Array.from({ length: count }, (_, i) => h(VoiceNotePlayer, { src: `/api/media/${i}` }))),
  }))
  app.use(createI18n({ legacy: false, locale: 'en', missingWarn: false, fallbackWarn: false, messages: { en: {} } }))
  const el = document.createElement('div')
  document.body.appendChild(el)
  app.mount(el)
}

const players = () => Array.from(document.querySelectorAll<HTMLElement>('[data-voice-note]'))
const audioOf = (p: HTMLElement) => p.querySelector('audio')!

function loadLength(p: HTMLElement, seconds: number) {
  const audio = audioOf(p)
  Object.defineProperty(audio, 'duration', { value: seconds, configurable: true })
  audio.dispatchEvent(new Event('loadedmetadata'))
}

describe('VoiceNotePlayer', () => {
  it('shows the length, then the position while playing', async () => {
    mount()
    const [p] = players()
    loadLength(p, 75)
    await nextTick()
    expect(p.querySelector('[data-voice-time]')!.textContent).toBe('1:15')

    p.querySelector<HTMLButtonElement>('[data-voice-toggle]')!.click()
    await nextTick()
    expect(p.querySelector('[data-voice-toggle]')!.getAttribute('aria-label')).toBe('Pause')

    const audio = audioOf(p)
    audio.currentTime = 9
    audio.dispatchEvent(new Event('timeupdate'))
    await nextTick()
    expect(p.querySelector('[data-voice-time]')!.textContent).toBe('0:09')
  })

  it('plays one voice note at a time', async () => {
    mount(2)
    const [a, b] = players()
    a.querySelector<HTMLButtonElement>('[data-voice-toggle]')!.click()
    await nextTick()
    b.querySelector<HTMLButtonElement>('[data-voice-toggle]')!.click()
    await nextTick()
    expect(audioOf(a).paused).toBe(true)
    expect(audioOf(b).paused).toBe(false)
  })

  it('cycles the speed through 1×, 1.5× and 2×', async () => {
    mount()
    const [p] = players()
    const rate = p.querySelector<HTMLButtonElement>('[data-voice-rate]')!
    expect(rate.textContent!.trim()).toBe('1×')
    rate.click()
    await nextTick()
    expect(rate.textContent!.trim()).toBe('1.5×')
    expect(audioOf(p).playbackRate).toBe(1.5)
    rate.click()
    rate.click()
    await nextTick()
    expect(rate.textContent!.trim()).toBe('1×')
  })

  it('offers a download when the browser cannot play the file', async () => {
    mount()
    const [p] = players()
    audioOf(p).dispatchEvent(new Event('error'))
    await nextTick()
    expect(p.querySelector('[data-voice-toggle]')).toBeNull()
    expect(p.querySelector('[data-voice-failed] a')!.getAttribute('href')).toBe('/api/media/0')
  })
})
