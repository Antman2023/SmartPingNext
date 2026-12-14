<template>
  <div ref="container" class="monitor-chart-slot">
    <slot v-if="!lazy || nearby" />
  </div>
</template>

<script lang="ts">
import type { Ref } from 'vue'

const visibility = new WeakMap<Element, Ref<boolean>>()
let observer: IntersectionObserver | undefined
</script>

<script setup lang="ts">
import { ref, watch } from 'vue'

const props = defineProps<{ lazy: boolean }>()
const container = ref<HTMLElement>()
const nearby = ref(false)

// Share one observer across the grid. Release off-screen canvases as the user scrolls.
watch([container, () => props.lazy], ([element, lazy], _, cleanup) => {
  if (!element || !lazy) return
  if (typeof IntersectionObserver === 'undefined') {
    nearby.value = true
    return
  }
  observer ??= new IntersectionObserver((entries) => {
    for (const entry of entries) {
      const state = visibility.get(entry.target)
      if (state) state.value = entry.isIntersecting
    }
  }, { rootMargin: '350px' })
  visibility.set(element, nearby)
  observer.observe(element)
  cleanup(() => {
    observer?.unobserve(element)
    visibility.delete(element)
    nearby.value = false
  })
})
</script>

<style scoped>
.monitor-chart-slot {
  width: 100%;
  min-height: inherit;
}
</style>
