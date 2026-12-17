<script>
  let { children, style = '' } = $props()
</script>
<span class="z-kbd" {style}>{@render children()}</span>
