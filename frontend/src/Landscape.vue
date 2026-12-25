<script setup lang="ts">
defineProps<{ tall?: boolean }>()
// A deterministic ink landscape. Draw distant ridges first and reserve the left for text.
let seed = 38
function rnd() {
  seed = (seed * 16807) % 2147483647
  return seed / 2147483647
}
const layers = [
  { color: '#cee0ce', y: [105, 92, 80, 83, 52, 70, 38, 62, 23, 44, 29, 55, 24, 48, 25], s: 0 },
  { color: '#a8cdbc', y: [116, 109, 82, 95, 81, 95, 83, 62, 87, 54, 58, 74, 57, 31, 12], s: 0 },
  { color: '#74ad99', y: [125, 112, 111, 112, 103, 83, 100, 105, 87, 94, 74, 63, 68, 44, 56], s: 4 },
  {
    color: '#418876',
    y: [155, 150, 150, 135, 108, 105, 106, 120, 129, 111, 105, 80, 79, 61, 46],
    s: 13,
  },
  {
    color: '#296655',
    y: [184, 184, 184, 154, 146, 140, 118, 138, 150, 146, 124, 123, 89, 79, 68],
    s: 23,
  },
  {
    color: '#13493f',
    y: [200, 200, 200, 190, 172, 155, 148, 141, 151, 161, 160, 146, 122, 111, 96],
    s: 49,
  },
].map(({ color, y, s }) => {
  const points = Array.from({ length: 421 }, (_, i) => {
    const t = i / 30,
      j = Math.floor(t),
      base = y[j] + ((y[j + 1] ?? y[j]) - y[j]) * (t - j)
    return [i * 2, base + Math.sin(i * 0.13) * 2 + Math.sin(i * 0.39) * 0.9 + rnd() * 2.7]
  })
  const trees = points
    .filter((_, i) => s && i % Math.ceil(s / 7) === 0)
    .map(([x, h]) => {
      const size = s * (0.12 + rnd() ** 2 * 0.94)
      return 'translate(' + x + ' ' + (h + 2) + ') scale(' + size / 100 + ')'
    })
  return { color, trees, line: 'M' + points.map((p) => p.join(',')).join('L') + 'V180H0Z' }
})
const boughs = Array.from({ length: 18 }, (_, i) => {
  const y = -98 + i * 4.8,
    w = (2 + i * 0.77) * (0.8 + 0.4 * rnd())
  return (
    'M0 ' + y + 'l' + -w + ' ' + w * 0.98 + 'l' + w + ' ' + -w * 0.35 + 'l' + w + ' ' + w * 0.32 + 'Z'
  )
}).join('')
</script>
<template>
  <svg class="landscape" viewBox="0 0 840 156" preserveAspectRatio="none" aria-hidden="true">
    <defs>
      <linearGradient id="sky" x2="0" y2="1">
        <stop stop-color="#d7e9e2" />
        <stop offset=".62" stop-color="#f6edd1" />
      </linearGradient>
      <linearGradient id="fade">
        <stop stop-color="#eaf2e9" />
        <stop offset=".26" stop-color="#eaf2e9" stop-opacity=".9" />
        <stop offset=".58" stop-color="#eaf2e9" stop-opacity="0" />
      </linearGradient>
      <filter id="grain">
        <feTurbulence type="fractalNoise" baseFrequency=".83" numOctaves="3" stitchTiles="stitch" />
      </filter>
      <g id="pine">
        <path :d="boughs" />
        <path d="M0-100L-1 0H1Z" />
      </g>
    </defs>
    <rect width="840" height="156" fill="url(#sky)" />
    <ellipse cx="606" cy="37" :rx="tall ? 40 : 27" :ry="tall ? 22 : 27" fill="#f5ba78" />
    <path
      fill="#fffaeb"
      opacity=".7"
      d="M412 44l60-5 72 3 38 3H412m148-17 64-2 43 2zM280 71l70-8 160 9z"
    />
    <g v-for="l in layers" :key="l.color" :fill="l.color">
      <path :d="l.line" />
      <use v-for="t in l.trees" :key="t" href="#pine" :transform="t" />
    </g>
    <path
      fill="#f5f3d9"
      opacity=".9"
      d="M427 113q-44 6-4 8t-6 8l-45 9 28 20h35l-49-20 46-9q36-7-7-9t2-7"
    />
    <g fill="#103f36">
      <use href="#pine" transform="translate(793 151) scale(1.13)" />
      <use href="#pine" transform="translate(759 160) scale(.84)" />
      <use href="#pine" transform="translate(825 124) scale(.95)" />
    </g>
    <g fill="none" stroke="#285248" stroke-width="1.5" stroke-linecap="round">
      <path d="M452 38q6-1 9 4 2-6 8-7m10-9q4 0 6 3 2-5 6-5m-68 21q5 0 7 3 2-5 6-5" />
    </g>
    <rect width="840" height="156" fill="url(#fade)" />
    <rect width="840" height="156" filter="url(#grain)" opacity=".13" style="mix-blend-mode: multiply" />
    <rect width="840" height="156" fill="url(#fade)" opacity=".7" />
  </svg>
</template>
