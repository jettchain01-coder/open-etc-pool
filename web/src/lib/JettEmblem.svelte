<script lang="ts">
  let { size = 42, state = 'idle' } = $props<{
    size?: number;
    state?: 'idle' | 'investigating' | 'verified';
  }>();
</script>

<span class="jett-emblem" class:investigating={state === 'investigating'} class:verified={state === 'verified'} style:width="{size}px" style:height="{size}px" aria-label="JETT intelligence emblem" role="img">
  <svg viewBox="0 0 64 64" fill="none" aria-hidden="true">
    <path d="M32 4 54 17v30L32 60 10 47V17L32 4Z" />
    <path d="M32 12 47 21v22L32 52 17 43V21L32 12Z" />
    <path d="M32 19 39 32 32 45 25 32 32 19Z" />
    <path d="M32 4v15M54 17 39 32M54 47 39 32M32 60V45M10 47l15-15M10 17l15 15" />
    <circle cx="32" cy="32" r="3" />
  </svg>
</span>

<style>
  .jett-emblem {
    display: inline-grid;
    place-items: center;
    flex: 0 0 auto;
    color: #8bdcf0;
    filter: drop-shadow(0 0 8px #8bdcf044);
  }

  .jett-emblem svg {
    width: 100%;
    height: 100%;
    overflow: visible;
  }

  .jett-emblem path {
    stroke: currentColor;
    stroke-width: 1.45;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .jett-emblem path:nth-of-type(3) {
    fill: #8bdcf022;
    stroke-width: 1.8;
  }

  .jett-emblem circle {
    fill: #dce6ef;
    stroke: #8bdcf0;
    stroke-width: 1.5;
  }

  .jett-emblem.investigating {
    animation: jett-scan 1.8s ease-in-out infinite;
  }

  .jett-emblem.verified {
    color: #7fcba0;
    filter: drop-shadow(0 0 9px #7fcba066);
  }

  @keyframes jett-scan {
    50% { transform: rotate(45deg); filter: drop-shadow(0 0 13px #8bdcf088); }
  }

  @media (prefers-reduced-motion: reduce) {
    .jett-emblem.investigating { animation: none; }
  }
</style>
