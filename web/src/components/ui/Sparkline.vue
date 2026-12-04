<script setup lang="ts">
import { computed, useId } from 'vue'

// A faint trend line with a filled area under it, as the backdrop of a card. Decorative: the card's text says what
// it shows, so it is hidden from assistive technology.
const props = defineProps<{
  values: number[]
  /** Top of the scale; defaults to the largest value. */
  max?: number
}>()

const W = 100
const H = 40
const id = useId()

const points = computed(() => {
  const v = props.values
  if (v.length < 2) return []
  const top = props.max ?? Math.max(...v)
  if (top <= 0) return v.map((_, i) => [(i / (v.length - 1)) * W, H - 1])
  // A little room at the top and bottom, so the line is not clipped.
  return v.map((value, i) => [(i / (v.length - 1)) * W, H - 2 - (Math.min(value, top) / top) * (H - 6)])
})
const line = computed(() => points.value.map(([x, y], i) => `${i ? 'L' : 'M'}${x.toFixed(2)},${y.toFixed(2)}`).join(' '))
const area = computed(() => (points.value.length ? `${line.value} L${W},${H} L0,${H} Z` : ''))
</script>

<template>
  <svg v-if="points.length" class="sparkline" :viewBox="`0 0 ${W} ${H}`" preserveAspectRatio="none" aria-hidden="true">
    <defs>
      <linearGradient :id="id" x1="0" y1="0" x2="0" y2="1">
        <stop offset="0" stop-color="currentColor" stop-opacity="0.35" />
        <stop offset="1" stop-color="currentColor" stop-opacity="0" />
      </linearGradient>
    </defs>
    <path :d="area" :fill="`url(#${id})`" />
    <path :d="line" fill="none" stroke="currentColor" stroke-width="2" vector-effect="non-scaling-stroke" stroke-linejoin="round" />
  </svg>
</template>

<style scoped>
.sparkline {
  display: block;
  width: 100%;
  height: 100%;
}
</style>
