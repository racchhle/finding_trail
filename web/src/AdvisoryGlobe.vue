<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { land } from './advisoryLand'

const props = defineProps<{ paused: boolean }>()
const canvas = ref<HTMLCanvasElement>()
const radians = Math.PI / 180
const tilt = 28 * radians
const sinTilt = Math.sin(tilt)
const cosTilt = Math.cos(tilt)
const points = land.map(([longitude, latitude]) => {
 const lon = longitude * radians / 100
 const lat = latitude * radians / 100
 const ring = Math.cos(lat)
 return { x: ring * Math.cos(lon), y: Math.sin(lat), z: ring * Math.sin(lon) }
})

// Illustrative positions distributed across land, independent of the advisory feed.
const signals = new Map(
 [[-123,49],[-79,44],[-47,-16],[12,49],[31,30],[77,29],[104,37],[128,44],[137,-24]]
 .map(([lon,lat], index) => {
  let closest = 0
  let distance = Infinity
  land.forEach(([longitude,latitude], point) => {
   const delta = (longitude / 100 - lon) ** 2 + (latitude / 100 - lat) ** 2
   if (delta < distance) {
    closest = point
    distance = delta
   }
  })
  return [points[closest], index] as const
 })
)

let redraw = () => {}
let dispose = () => {}
watch(() => props.paused, () => redraw())
onUnmounted(() => dispose())

onMounted(() => {
 const surface = canvas.value
 const context = surface?.getContext('2d')
 if (!surface || !context) return
 const ctx = context
 const motion = matchMedia('(prefers-reduced-motion: reduce)')
 const centerX = 160, centerY = 165, radius = 141
 ctx.scale(2,2)
 const ocean = ctx.createRadialGradient(112, 71, 12, centerX, centerY, radius)
 ocean.addColorStop(0, '#384658')
 ocean.addColorStop(.72, '#141d2c')
 ocean.addColorStop(1, '#0b121d')
 let elapsed = 0
 let rotation = 103 * radians, frame = 0, previous = 0, visible = true

 function draw(time: number) {
  frame = 0
  if (!visible) return
  if (previous && time && time - previous < 32) {
   frame = requestAnimationFrame(draw)
   return
  }

  const moving = !props.paused && !motion.matches
  if (moving && previous && time) {
   const delta = Math.min(time - previous,100)
   rotation += delta * .00012
   elapsed += delta
  }
  previous = time

  ctx.clearRect(0,0,320,156)
  ctx.beginPath()
  ctx.arc(centerX,centerY,radius,0,2*Math.PI)
  ctx.fillStyle = ocean
  ctx.shadowColor = '#9dbbd888'
  ctx.shadowBlur = 14
  ctx.fill()
  ctx.shadowBlur = 0
  ctx.strokeStyle = '#bcd8f4aa'
  ctx.lineWidth = 1
  ctx.stroke()

  const cos = Math.cos(rotation), sin = Math.sin(rotation)
  const visibleSignals: {x:number; y:number; depth:number; phase:number}[] = []
  ctx.fillStyle = '#e9f4ff'
  for (const point of points) {
   const facing = point.x * cos + point.z * sin
   const depth = facing * cosTilt + point.y * sinTilt
   if (depth <= .05) continue
   const x = centerX + (point.z * cos - point.x * sin) * radius
   const y = centerY - (point.y * cosTilt - facing * sinTilt) * radius
   if (y > 157) continue
   const phase = signals.get(point)
   if (phase !== undefined) visibleSignals.push({x,y,depth,phase})
   ctx.globalAlpha = .28 + .68 * depth
   ctx.beginPath()
   ctx.arc(x,y,.42 + .41 * depth,0,2*Math.PI)
   ctx.fill()
  }
  for (const {x,y,depth,phase} of visibleSignals) {
   const pulse = .5 + .5 * Math.sin(elapsed / 650 + phase * 1.9)
   const visibility = Math.min(1, (depth - .05) / .2)
   ctx.globalAlpha = visibility * (.22 + .26 * pulse)
   ctx.strokeStyle = '#ff9a58'
   ctx.beginPath()
   ctx.arc(x,y,3.5 + 3.5 * pulse,0,2*Math.PI)
   ctx.stroke()
   ctx.globalAlpha = visibility
   ctx.fillStyle = '#ffc48a'
   ctx.shadowColor = '#ff8348'
   ctx.shadowBlur = 9
   ctx.beginPath()
   ctx.arc(x,y,1.9 + .55 * pulse,0,2*Math.PI)
   ctx.fill()
  }
  ctx.shadowBlur = 0

  ctx.globalAlpha = 1
  if (moving) frame = requestAnimationFrame(draw)
 }

 redraw = () => {
  cancelAnimationFrame(frame)
  previous = 0
  draw(0)
 }
 const observer = new IntersectionObserver(([entry]) => {
  visible = entry.isIntersecting
  redraw()
 })
 observer.observe(surface)
 motion.addEventListener('change',redraw)
 redraw()
 dispose = () => {
  observer.disconnect()
  cancelAnimationFrame(frame)
  motion.removeEventListener('change',redraw)
 }
})
</script>

<template><canvas ref="canvas" width="640" height="312" aria-hidden="true" /></template>

<style scoped>
canvas {
 display: block;
 width: 100%;
 max-width: 320px;
 height: auto;
 margin: .3rem auto 0;
}
</style>
