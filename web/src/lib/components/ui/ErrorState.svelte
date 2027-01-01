<script lang="ts">
  import Button from './Button.svelte';

  let { text, onRetry }: { text: string; onRetry?: () => void } = $props();
</script>

<!-- 列表错误态：常驻可见 + role=alert 播报，不再只靠自动消失的 toast。 -->
<div class="empty" role="alert">
  <span class="empty__text">{text}</span>
  {#if onRetry}
    <Button variant="secondary" size="sm" onclick={onRetry}>重试</Button>
  {/if}
</div>
