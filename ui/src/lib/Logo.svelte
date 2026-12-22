<script lang="ts">
  // The Lanthra mark: three stations on one line, the last one lit — a fix proven by three clean
  // runs (docs/10 §2.4). Stations take the text colour so the mark follows light and dark.
  let { size = 18 }: { size?: number } = $props();
</script>

<svg aria-hidden="true" width={Math.round(size * 2.56)} height={size} viewBox="0 0 46 18">
  <path d="M5 9h33" stroke="currentColor" stroke-width="3" />
  <circle cx="5" cy="9" r="4.5" fill="currentColor" />
  <circle cx="19.5" cy="9" r="4.5" fill="currentColor" />
  <circle cx="38" cy="9" r="6.2" fill="var(--marka)" stroke="currentColor" stroke-width="2.4" />
</svg>
