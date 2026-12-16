<template>
  <div class="space-y-3">
    <div class="card flex flex-wrap items-center gap-2 p-3">
      <Icon name="terminal" :size="16" />
      <span class="text-sm">
        Shell as <strong>{{ auth.user?.username ?? 'the signed-in user' }}</strong>
      </span>
      <button type="button" class="btn ml-auto" :disabled="connecting" @click="start">
        <Icon name="rotate-cw" :size="16" /> New session
      </button>
    </div>

    <p v-if="error" role="alert" class="card border-red-500/50 text-sm text-red-600 dark:text-red-400">{{ error }}</p>

    <div class="card overflow-hidden p-0">
      <div ref="termEl" class="h-[32rem] w-full bg-[#0b0f14]" />
    </div>
  </div>
</template>

<script setup>
import { onBeforeUnmount, onMounted, ref } from 'vue'
import axios from 'axios'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import Icon from './Icon.vue'
import { useAuthStore } from '@/store/auth'

const auth = useAuthStore()
const termEl = ref(null)
const error = ref('')
const connecting = ref(true)

let term = null
let fitAddon = null
let source = null
let resizeObserver = null
let resizeTimer = null
let sessionId = null
let ended = false
let disposed = false

async function start() {
  cleanupSession()
  error.value = ''
  ended = false
  connecting.value = true

  try {
    fit()
    const { data } = await axios.post(`/api/terminal?cols=${term.cols}&rows=${term.rows}`)
    sessionId = data.id
    connectStream()
  } catch (e) {
    connecting.value = false
    error.value = e.response?.data?.error || 'Failed to start the terminal session'
  }
}

function connectStream() {
  source = new EventSource(`/api/terminal/stream?id=${encodeURIComponent(sessionId)}`)

  source.addEventListener('out', (ev) => {
    term.write(JSON.parse(ev.data).out)
  })
  source.addEventListener('exit', () => {
    endSession('Session ended. Open a new one to continue.')
  })
  source.onerror = () => {
    // The server closes the stream when the shell exits; EventSource would
    // otherwise retry forever against a session that no longer exists.
    if (!ended) endSession('Connection lost.')
  }
  connecting.value = false
}

function endSession(message) {
  ended = true
  if (source) {
    source.close()
    source = null
  }
  sessionId = null
  term.write(`\r\n\x1b[33m${message}\x1b[0m\r\n`)
}

function sendInput(data) {
  if (!sessionId) return
  axios.post('/api/terminal/input', { id: sessionId, data }).catch(() => {})
}

function sendResize() {
  if (!sessionId) return
  axios.post('/api/terminal/resize', { id: sessionId, cols: term.cols, rows: term.rows }).catch(() => {})
}

function fit() {
  try {
    fitAddon?.fit()
  } catch {
    // The container can be momentarily unmeasurable during mount.
  }
}

function cleanupSession() {
  if (source) {
    source.close()
    source = null
  }
  sessionId = null
}

onMounted(() => {
  term = new Terminal({
    cursorBlink: true,
    fontSize: 13,
    fontFamily: "ui-monospace, SFMono-Regular, Menlo, Consolas, 'Liberation Mono', monospace",
    theme: {
      background: '#0b0f14',
      foreground: '#d7dde5',
      cursor: '#d7dde5',
      selectionBackground: '#31445a',
    },
  })
  fitAddon = new FitAddon()
  term.loadAddon(fitAddon)
  term.open(termEl.value)
  term.onData(sendInput)
  term.onResize(sendResize)
  fit()

  // Keep the PTY size in sync with the panel size (debounced).
  resizeObserver = new ResizeObserver(() => {
    clearTimeout(resizeTimer)
    resizeTimer = setTimeout(() => {
      fit()
      sendResize()
    }, 150)
  })
  resizeObserver.observe(termEl.value)

  start()
})

onBeforeUnmount(() => {
  disposed = true
  clearTimeout(resizeTimer)
  resizeObserver?.disconnect()
  cleanupSession()
  term?.dispose()
})
</script>
