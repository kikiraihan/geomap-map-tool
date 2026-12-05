<script setup>
// Dialog input koordinat manual: desimal / DMS (paste dari Excel) atau UTM.
import { computed, ref } from 'vue'
import { parseCoordinateText, parseUtmText } from '../lib/coords.js'
import { areaM2, fmt, polygonFromLatLngs, hasKinks } from '../lib/geo.js'

const props = defineProps({
  title: { type: String, default: 'Input Koordinat Manual' },
  initial: { type: String, default: '' },
  submitLabel: { type: String, default: 'Buat Poligon' },
})
const emit = defineEmits(['apply', 'close'])

const tab = ref('geo')
const text = ref(props.initial)
const order = ref('latlng')
const zone = ref(49)
const south = ref(true)

const EXAMPLE = `-6.175000, 106.827000
-6.175000, 106.827900
-6.175900, 106.827900
-6.175900, 106.827000`
const EXAMPLE_UTM = `702161.5  9317103.2
702260.9  9317103.0
702260.7  9317003.6
702161.3  9317003.8`

const parsed = computed(() =>
  tab.value === 'utm' ? parseUtmText(text.value, Number(zone.value), south.value) : parseCoordinateText(text.value, order.value),
)
const geometry = computed(() => (parsed.value.points.length >= 3 ? polygonFromLatLngs(parsed.value.points) : null))
const area = computed(() => areaM2(geometry.value))
const kink = computed(() => geometry.value && hasKinks(geometry.value))
const canApply = computed(() => parsed.value.points.length >= 3)

function useExample() {
  text.value = tab.value === 'utm' ? EXAMPLE_UTM : EXAMPLE
  if (tab.value === 'utm') {
    zone.value = 48
    south.value = true
  }
}

async function readFile(e) {
  const file = e.target.files?.[0]
  if (!file) return
  text.value = await file.text()
  e.target.value = ''
}

function apply() {
  if (!canApply.value) return
  emit('apply', parsed.value.points)
}
</script>

<template>
  <div class="modal-backdrop" @mousedown.self="emit('close')">
    <div class="modal" role="dialog" aria-modal="true">
      <header>
        <h3>{{ title }}</h3>
        <button class="btn btn--ghost btn--sm" style="margin-left: auto" @click="emit('close')">✕</button>
      </header>
      <div class="body">
        <div class="tabs">
          <button :class="{ on: tab === 'geo' }" @click="tab = 'geo'">Lintang / Bujur (Desimal / DMS)</button>
          <button :class="{ on: tab === 'utm' }" @click="tab = 'utm'">UTM (X / Y meter)</button>
        </div>

        <template v-if="tab === 'geo'">
          <p class="hint" style="margin-top: 0">
            Satu titik per baris, minimal 3 titik, urut mengelilingi lokasi. Bisa paste langsung dari Excel.
            Format didukung: <code>-6.1750, 106.8270</code> · <code>-6,1750 106,8270</code> ·
            <code>6°10'30"S 106°49'37"E</code> · <code>6 10 30 LS; 106 49 37 BT</code>.
          </p>
          <label class="label">Urutan kolom</label>
          <select v-model="order" class="input">
            <option value="latlng">Lintang (Y), Bujur (X) — mis. -6.17, 106.82</option>
            <option value="lnglat">Bujur (X), Lintang (Y) — mis. 106.82, -6.17</option>
          </select>
        </template>
        <template v-else>
          <p class="hint" style="margin-top: 0">
            Koordinat UTM WGS 84: Easting (X) dan Northing (Y) per baris. Indonesia berada di zona 46–54.
          </p>
          <div class="row">
            <div class="grow">
              <label class="label">Zona UTM</label>
              <select v-model="zone" class="input">
                <option v-for="z in [46, 47, 48, 49, 50, 51, 52, 53, 54]" :key="z" :value="z">Zona {{ z }}</option>
              </select>
            </div>
            <div class="grow">
              <label class="label">Belahan bumi</label>
              <select v-model="south" class="input">
                <option :value="true">Selatan (S) — mis. Jawa, Bali, NTT</option>
                <option :value="false">Utara (N) — mis. Aceh, Kaltara</option>
              </select>
            </div>
          </div>
        </template>

        <label class="label">Daftar koordinat</label>
        <textarea v-model="text" class="input" rows="9" spellcheck="false" :placeholder="tab === 'utm' ? EXAMPLE_UTM : EXAMPLE"></textarea>
        <div class="row" style="margin-top: 6px">
          <button class="btn btn--sm" @click="useExample">Isi contoh</button>
          <label class="btn btn--sm">
            Buka .csv / .txt
            <input type="file" accept=".csv,.txt" hidden @change="readFile" />
          </label>
          <span class="grow"></span>
          <span class="hint" style="margin: 0">{{ parsed.points.length }} titik terbaca</span>
        </div>

        <div v-if="parsed.errors.length" class="alert alert--err" style="margin-top: 10px">
          <div v-for="e in parsed.errors.slice(0, 5)" :key="e.line">
            Baris {{ e.line }}: {{ e.msg }} — <code>{{ e.text }}</code>
          </div>
          <div v-if="parsed.errors.length > 5">… dan {{ parsed.errors.length - 5 }} baris lain</div>
        </div>
        <div v-else-if="kink" class="alert alert--warn" style="margin-top: 10px">
          Garis batas saling berpotongan. Periksa urutan titik (harus berurutan searah/berlawanan jarum jam).
        </div>
        <div v-else-if="geometry" class="alert alert--ok" style="margin-top: 10px">
          Perkiraan luas: <b>{{ fmt.area(area) }}</b> ({{ fmt.ha(area) }})
        </div>
      </div>
      <footer>
        <button class="btn" @click="emit('close')">Batal</button>
        <button class="btn btn--primary" :disabled="!canApply" @click="apply">{{ submitLabel }}</button>
      </footer>
    </div>
  </div>
</template>
