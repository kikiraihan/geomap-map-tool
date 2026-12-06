<script setup>
import { num } from '../../lib/admin.js'
defineProps({ list: { type: Object, required: true } })
</script>

<template>
  <div class="adm-pager">
    <span v-if="list.loading">Memuat…</span>
    <span>{{ num(list.total) }} data · hal. {{ list.page }} / {{ list.pages }}</span>
    <button class="btn btn--sm" :disabled="list.page <= 1 || list.loading" @click="list.load(list.page - 1)">‹ Sebelumnya</button>
    <button class="btn btn--sm" :disabled="list.page >= list.pages || list.loading" @click="list.load(list.page + 1)">Berikutnya ›</button>
  </div>
</template>
