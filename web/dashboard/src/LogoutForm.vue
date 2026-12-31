<script setup lang="ts">
import { csrf } from './projects'
</script>
<template>
  <form method="post" action="/admin/logout">
    <input type="hidden" name="csrf" :value="csrf" />
    <button class="link">Log out</button>
  </form>
</template>
