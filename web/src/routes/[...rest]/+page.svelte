<script lang="ts">
  // 多段深链（如 /a/b）：原 App 只看首段，这里同样交给 TabRouter 回落。
  import TabRouter from '../../lib/TabRouter.svelte';
</script>

<TabRouter />
