<script setup lang="ts">
import type { Sections } from "../api";

defineProps<{ modelValue: Sections; showEnable: boolean; kind: "image" | "audio" | "video" }>();
</script>

<template>
  <div class="cards">
    <section v-if="kind === 'image'" class="card">
      <div class="card-head">
        <h3>Image</h3>
        <label v-if="showEnable" class="check"><input v-model="modelValue.image.enabled" type="checkbox" /> On</label>
      </div>
      <div class="grid-2">
        <label class="field">
          <span>Format</span>
          <select v-model="modelValue.image.format">
            <option value="">Keep</option>
            <option value="jpeg">JPEG</option>
            <option value="png">PNG</option>
            <option value="webp">WebP</option>
            <option value="gif">GIF</option>
            <option value="bmp">BMP</option>
            <option value="ico">ICO</option>
          </select>
        </label>
        <label class="field">
          <span>Fit</span>
          <select v-model="modelValue.image.fit_mode">
            <option value="fit">Inside box</option>
            <option value="exact">Exact</option>
          </select>
        </label>
        <label class="field"><span>Width</span><input v-model.number="modelValue.image.width" type="number" min="0" /></label>
        <label class="field"><span>Height</span><input v-model.number="modelValue.image.height" type="number" min="0" /></label>
        <label class="check"><input v-model="modelValue.image.preserve_aspect" type="checkbox" /> Keep aspect</label>
        <label class="field"><span>Quality</span><input v-model.number="modelValue.image.quality" type="number" min="1" max="100" /></label>
      </div>
    </section>

    <section v-if="kind === 'audio'" class="card">
      <div class="card-head">
        <h3>Audio</h3>
        <label v-if="showEnable" class="check"><input v-model="modelValue.audio.enabled" type="checkbox" /> On</label>
      </div>
      <div class="grid-2">
        <label class="field"><span>Codec</span><input v-model="modelValue.audio.codec" /></label>
        <label class="field"><span>Bitrate</span><input v-model="modelValue.audio.bitrate" /></label>
        <label class="field"><span>Container</span><input v-model="modelValue.audio.container" /></label>
        <label class="check"><input v-model="modelValue.audio.keep_original_if_larger" type="checkbox" /> Keep original if larger</label>
        <label class="field" style="grid-column: 1 / -1"><span>Custom flags</span><input v-model="modelValue.audio.custom_flags" /></label>
      </div>
    </section>

    <section v-if="kind === 'video'" class="card">
      <div class="card-head">
        <h3>Video</h3>
        <label v-if="showEnable" class="check"><input v-model="modelValue.video.enabled" type="checkbox" /> On</label>
      </div>
      <div class="grid-2">
        <label class="field"><span>Video codec</span><input v-model="modelValue.video.video_codec" /></label>
        <label class="field"><span>Audio codec</span><input v-model="modelValue.video.audio_codec" /></label>
        <label class="field"><span>Resolution</span><input v-model="modelValue.video.resolution" placeholder="1080p" /></label>
        <label class="field"><span>CRF</span><input v-model="modelValue.video.crf" /></label>
        <label class="field"><span>Preset</span><input v-model="modelValue.video.preset" /></label>
        <label class="field"><span>Container</span><input v-model="modelValue.video.container" /></label>
        <label class="check"><input v-model="modelValue.video.keep_extra_streams" type="checkbox" /> Keep extra streams</label>
        <label class="check"><input v-model="modelValue.video.keep_original_if_larger" type="checkbox" /> Keep original if larger</label>
        <label class="field" style="grid-column: 1 / -1"><span>Custom flags</span><input v-model="modelValue.video.custom_flags" /></label>
      </div>
    </section>
  </div>
</template>
