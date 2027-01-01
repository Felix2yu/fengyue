<script lang="ts">
  import Spinner from './Spinner.svelte';

  let { text = '加载中…' }: { text?: string } = $props();
</script>

<!-- 列表加载态：用 role=status 播报，图标本身是装饰。 -->
<div class="empty" role="status">
  <Spinner />
  <span class="empty__text">{text}</span>
</div>
