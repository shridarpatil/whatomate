<script lang="ts">
// Shared by every player on the page: only one voice note plays at a time,
// as in WhatsApp.
let active: HTMLAudioElement | null = null
</script>

<script setup lang="ts">
// Voice note player for chat bubbles, laid out like WhatsApp's: a round
// play/pause button, a seekable track, the time, and a speed toggle. The
// browser's own <audio controls> collapses to a bare menu in a narrow bubble.
import { ref, computed, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import { Play, Pause, Download } from '@/lib/icons'

const props = defineProps<{ src: string }>()
const { t } = useI18n()

const audio = ref<HTMLAudioElement | null>(null)
const playing = ref(false)
const current = ref(0)
const duration = ref(0)
const rate = ref(1)
const failed = ref(false)

const RATES = [1, 1.5, 2]


function formatTime(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) seconds = 0
  const s = Math.floor(seconds)
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
}

// Before playback starts, show the length; once started, the position.
const shownTime = computed(() => formatTime(current.value > 0 || playing.value ? current.value : duration.value))
const progress = computed(() => (duration.value > 0 ? Math.min(100, (current.value / duration.value) * 100) : 0))

function onLoadedMetadata() {
  const el = audio.value
  if (!el) return
  if (Number.isFinite(el.duration)) {
    duration.value = el.duration
    return
  }
  // Ogg/Opus voice notes often report an infinite length until the browser
  // has read to the end. Seeking far ahead makes it work the length out.
  const fix = () => {
    el.removeEventListener('timeupdate', fix)
    if (Number.isFinite(el.duration)) duration.value = el.duration
    el.currentTime = 0
    current.value = 0
  }
  el.addEventListener('timeupdate', fix)
  el.currentTime = 1e101
}

function onDurationChange() {
  const d = audio.value?.duration
  if (d !== undefined && Number.isFinite(d)) duration.value = d
}

function onTimeUpdate() {
  if (audio.value && Number.isFinite(audio.value.currentTime) && audio.value.currentTime < 1e100) {
    current.value = audio.value.currentTime
  }
}

function onEnded() {
  playing.value = false
  current.value = 0
  if (active === audio.value) active = null
}

async function toggle() {
  const el = audio.value
  if (!el || failed.value) return
  if (!el.paused) {
    el.pause()
    return
  }
  if (active && active !== el) active.pause()
  active = el
  el.playbackRate = rate.value
  try {
    await el.play()
  } catch {
    playing.value = false
  }
}

function seek(event: Event) {
  const el = audio.value
  const pct = Number((event.target as HTMLInputElement).value)
  if (!el || !duration.value) return
  el.currentTime = (pct / 100) * duration.value
  current.value = el.currentTime
}

function cycleRate() {
  rate.value = RATES[(RATES.indexOf(rate.value) + 1) % RATES.length]
  if (audio.value) audio.value.playbackRate = rate.value
}

onBeforeUnmount(() => {
  audio.value?.pause()
  if (active === audio.value) active = null
})
</script>

<template>
  <div class="voice-note" data-voice-note>
    <audio
      ref="audio"
      :src="props.src"
      preload="metadata"
      @loadedmetadata="onLoadedMetadata"
      @durationchange="onDurationChange"
      @timeupdate="onTimeUpdate"
      @play="playing = true"
      @pause="playing = false"
      @ended="onEnded"
      @error="failed = true"
    />
    <template v-if="!failed">
      <button
        type="button"
        class="voice-note__toggle"
        :aria-label="playing ? t('chat.voiceNote.pause', 'Pause') : t('chat.voiceNote.play', 'Play')"
        data-voice-toggle
        @click="toggle"
      >
        <Pause v-if="playing" :size="18" />
        <Play v-else :size="18" />
      </button>
      <div class="voice-note__body">
        <input
          type="range"
          min="0"
          max="100"
          step="0.1"
          class="voice-note__track"
          :style="{ '--progress': `${progress}%` }"
          :value="progress"
          :aria-label="t('chat.voiceNote.seek', 'Position')"
          :disabled="!duration"
          data-voice-seek
          @input="seek"
        />
        <div class="voice-note__meta">
          <small data-voice-time>{{ shownTime }}</small>
          <button
            type="button"
            class="voice-note__rate"
            :aria-label="t('chat.voiceNote.speed', 'Playback speed')"
            data-voice-rate
            @click="cycleRate"
          >
            {{ rate }}×
          </button>
        </div>
      </div>
    </template>
    <div v-else class="voice-note__failed" data-voice-failed>
      <small>{{ t('chat.voiceNote.cantPlay', "This voice note can't be played here.") }}</small>
      <a :href="props.src" download class="voice-note__download">
        <Download :size="14" />{{ t('chat.voiceNote.download', 'Download') }}
      </a>
    </div>
  </div>
</template>

<style scoped>
.voice-note {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  /* WhatsApp-like width, but never wider than the bubble on a phone. */
  width: 15rem;
  max-width: 100%;
}

.voice-note__toggle {
  flex: none;
  min-height: 0;
  display: grid;
  place-items: center;
  width: 2.5rem;
  height: 2.5rem;
  padding: 0;
  border: none;
  border-radius: 50%;
  background: var(--primary);
  color: var(--primary-foreground);
  cursor: pointer;
}

.voice-note__toggle:focus-visible,
.voice-note__rate:focus-visible {
  outline: 2px solid var(--primary);
  outline-offset: 2px;
}

.voice-note__body {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
}

.voice-note__track {
  width: 100%;
  height: 1rem;
  margin: 0;
  background: transparent;
  appearance: none;
  -webkit-appearance: none;
  cursor: pointer;
}

.voice-note__track::-webkit-slider-runnable-track {
  height: 4px;
  border-radius: 2px;
  background: linear-gradient(to right, var(--primary) var(--progress), var(--border) var(--progress));
}

.voice-note__track::-moz-range-track {
  height: 4px;
  border-radius: 2px;
  background: linear-gradient(to right, var(--primary) var(--progress), var(--border) var(--progress));
}

.voice-note__track::-webkit-slider-thumb {
  -webkit-appearance: none;
  width: 12px;
  height: 12px;
  margin-top: -4px;
  border-radius: 50%;
  background: var(--primary);
}

.voice-note__track::-moz-range-thumb {
  width: 12px;
  height: 12px;
  border: none;
  border-radius: 50%;
  background: var(--primary);
}

.voice-note__track:disabled {
  cursor: default;
}

.voice-note__meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  color: var(--muted-foreground);
}

.voice-note__rate {
  height: 1.5rem;
  min-height: 0;
  min-width: 2.5rem;
  padding: 0 0.5rem;
  border: none;
  border-radius: 999px;
  background: var(--muted);
  color: var(--foreground);
  font-size: 0.75rem;
  line-height: 1.5rem;
  cursor: pointer;
}

.voice-note__failed {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  color: var(--muted-foreground);
}

.voice-note__download {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
}
</style>
