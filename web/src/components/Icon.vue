<template>
  <span
    class="icon inline-flex shrink-0 items-center justify-center"
    :style="{ width: px, height: px }"
    aria-hidden="true"
    v-html="svg"
  />
</template>

<script setup>
import { computed } from 'vue'

// Every SVG in assets/icons is bundled at build time and inlined as a string,
// so icons are served from the embedded binary and never fetched from a CDN.
const modules = import.meta.glob('../assets/icons/*.svg', {
  query: '?raw',
  import: 'default',
  eager: true,
})

const icons = {}
for (const [path, source] of Object.entries(modules)) {
  icons[path.split('/').pop().replace(/\.svg$/, '')] = source
}

const props = defineProps({
  name: { type: String, required: true },
  size: { type: [Number, String], default: 20 },
})

const px = computed(() => `${props.size}px`)

const svg = computed(() => {
  const source = icons[props.name]
  if (!source && import.meta.env.DEV) {
    console.warn(`[Icon] unknown icon "${props.name}"`)
  }
  return source || ''
})
</script>

<style scoped>
.icon :deep(svg) {
  width: 100%;
  height: 100%;
}
</style>
