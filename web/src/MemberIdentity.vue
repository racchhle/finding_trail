<script setup lang="ts">
import { computed } from 'vue'
import qrcode from 'qrcode-generator'

const props = defineProps<{ subject: string }>()
const image = computed(() => {
 const qr = qrcode(0, 'M')
 qr.addData(props.subject)
 qr.make()
 return qr.createDataURL(6)
})
</script>

<template>
 <section>
  <strong>QR anggota</strong>
  <img :src="image" alt="QR ID anggota untuk undangan proyek" />
  <a class="button secondary" :href="image" download="findingtrail-anggota.gif">Unduh QR</a>
 </section>
</template>

<style scoped>
section { text-align:center; margin-bottom:1rem; }
img { display:block; max-width:100%; margin:.75rem auto; border-radius:6px; }
a { text-decoration:none; }
</style>
