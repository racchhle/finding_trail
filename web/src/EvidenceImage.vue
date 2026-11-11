<script setup lang="ts">
import { onMounted, onUnmounted, shallowRef } from 'vue'
import { useAPI, errorMessage } from './api'
const { path, title } = defineProps<{path:string;title:string}>()
const api = useAPI()
const source = shallowRef('')
const error = shallowRef('')
let disposed = false
onMounted(async () => { try { const blob = await api.blob(path); if (!disposed) source.value = URL.createObjectURL(blob) } catch(e) { if (!disposed) error.value = errorMessage(e) } })
onUnmounted(() => { disposed = true; if (source.value) URL.revokeObjectURL(source.value) })
</script>
<template><p v-if="error" class="error" role="alert">{{ error }}</p><img v-if="source" :src="source" :alt="title" class="evidence-image" /><p v-else-if="!error" role="status">Memuat screenshot...</p></template>
<style scoped>.evidence-image{max-width:100%;height:auto;border:1px solid var(--border);border-radius:6px}</style>