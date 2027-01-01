<script lang="ts">
  import { Loader2 } from '@lucide/svelte';

  let { class: className = '' }: { class?: string } = $props();
</script>

<Loader2 size={14} class="animate-spin {className}" aria-hidden="true" />
