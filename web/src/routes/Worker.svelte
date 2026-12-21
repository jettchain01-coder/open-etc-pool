<script lang="ts">
  import { onMount, onDestroy } from 'svelte';
  import { getAccount, NotFoundError } from '../lib/api';
  import type { AccountResponse } from '../lib/types';
  import { formatHashrate, formatRelative, secondsToMs } from '../lib/format';

  let { login, workerId }: { login: string; workerId: string } = $props();
  let data = $state<AccountResponse | null>(null);
  let notFound = $state(false);
  let timer: ReturnType<typeof setInterval> | undefined;

  async function load() {
    try {
      data = await getAccount(login);
      notFound = false;
    } catch (error) {
      if (error instanceof NotFoundError) {
        data = null;
        notFound = true;
      }
      // Preserve the last good response during temporary API errors.
    }
  }

  onMount(() => {
    void load();
    timer = setInterval(load, 5000);
  });

  onDestroy(() => {
    if (timer) clearInterval(timer);
  });

  const worker = $derived(data?.workers?.[workerId] ?? null);

function displayLogin(value: string) {
  const address = value.trim();
  return address.length > 18
    ? address.slice(0, 8) + '…' + address.slice(-6)
    : address;
}
</script>

<svelte:head>
  <title>{workerId} · MIDNIGHT Worker Intelligence</title>
  <meta name="description" content="Worker-level mining telemetry for a MIDNIGHT POOL account." />
</svelte:head>

<section class="hero midnight-worker-page">
  <p class="worker-eyebrow">MIDNIGHT 2030 / WORKER INTELLIGENCE</p>
  <div class="worker-heading">
    <div>
      <p class="worker-kicker">MINING WORKER</p>
      <h1>{workerId}</h1>
      <p class="worker-account">ACCOUNT <span class="hash" title={login}>{displayLogin(login)}</span></p>
    </div>
    {#if worker}
      <span class="midnight-worker-state" class:offline={worker.offline} class:online={!worker.offline}>
        <i></i>{worker.offline ? 'OFFLINE' : 'ONLINE'}
      </span>
    {/if}
  </div>
  <nav class="worker-actions" aria-label="Worker navigation">
    <a href={'#/account/' + encodeURIComponent(login)}>← ALL ACCOUNT WORKERS</a>
    <a href="#/miners">PUBLIC MINER REGISTRY</a>
  </nav>
</section>

{#if notFound}
  <div class="callout callout-danger">
    <h2>Account not found</h2>
    <p>This account has no available mining telemetry.</p>
    <a href="#/miners">Return to miner registry</a>
  </div>
{:else if data && worker}
  <section class="worker-telemetry" aria-label="Worker telemetry">
    <article class="worker-metric">
      <span>HASHRATE · SHORT WINDOW</span>
      <strong>{formatHashrate(worker.hr)}</strong>
      <small>Approximately 30-minute average</small>
    </article>
    <article class="worker-metric">
      <span>HASHRATE · LONG WINDOW</span>
      <strong>{formatHashrate(worker.hr2)}</strong>
      <small>Approximately 3-hour average</small>
    </article>
    <article class="worker-metric">
      <span>LAST SHARE</span>
      <strong>{formatRelative(secondsToMs(worker.lastBeat))}</strong>
      <small>Last share timestamp reported by the pool</small>
    </article>
  </section>
  <section class="worker-detail-panel">
    <p class="worker-kicker">WORKER STATUS</p>
    <h2>{worker.offline ? 'No recent share activity' : 'Share activity detected'}</h2>
    <p>
      Status and hashrate are calculated from shares recorded by MIDNIGHT POOL.
      They are pool-side estimates, not direct readings from miner hardware.
    </p>
    <p class="worker-refresh">ACCOUNT API POLLING · 5 SECONDS</p>
  </section>
{:else if data}
  <div class="callout callout-danger">
    <h2>Worker not found</h2>
    <p>This worker ID is not present in the account's current telemetry.</p>
    <a href={'#/account/' + encodeURIComponent(login)}>Return to account</a>
  </div>
{:else}
  <div class="worker-detail-panel">
    <p class="worker-kicker">WORKER TELEMETRY</p>
    <h2>Loading worker data…</h2>
    <p>Retrieving this worker's account telemetry from the pool API.</p>
  </div>
{/if}

<style>
  .midnight-worker-page { padding: clamp(1.4rem, 4vw, 2.6rem); }
  .worker-eyebrow, .worker-kicker {
    color: var(--text-muted, #8d9aaa);
    font-size: .72rem;
    font-weight: 700;
    letter-spacing: .15em;
  }
  .worker-heading {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 1rem;
    margin: 2rem 0;
    flex-wrap: wrap;
  }
  .worker-heading h1 { margin: .35rem 0; overflow-wrap: anywhere; }
  .worker-account {
    color: var(--text-muted, #8d9aaa);
    font-size: .82rem;
    overflow-wrap: anywhere;
  }
  .worker-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 1.2rem;
    border-top: 1px solid var(--border, #ffffff18);
    padding-top: 1rem;
  }
  .worker-actions a {
    color: var(--text, inherit);
    font-size: .75rem;
    font-weight: 700;
    letter-spacing: .08em;
    text-decoration: none;
  }
  .worker-telemetry {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 1rem;
    margin: 1.2rem 0;
  }
  .worker-metric, .worker-detail-panel {
    min-width: 0;
    padding: 1.35rem;
    border: 1px solid var(--border, #ffffff18);
    border-radius: 12px;
    background: var(--surface, #ffffff06);
  }
  .worker-metric span, .worker-metric small {
    display: block;
    color: var(--text-muted, #8d9aaa);
  }
  .worker-metric span {
    font-size: .68rem;
    font-weight: 700;
    letter-spacing: .1em;
  }
  .worker-metric strong {
    display: block;
    margin: .8rem 0 .35rem;
    font-size: clamp(1.25rem, 3vw, 1.8rem);
    overflow-wrap: anywhere;
  }
  .worker-metric small { font-size: .75rem; }
  .worker-detail-panel { margin: 1.2rem 0; }
  .worker-detail-panel h2 { margin: .5rem 0; }
  .worker-detail-panel p { line-height: 1.65; }
  .worker-refresh {
    color: var(--text-muted, #8d9aaa);
    font-size: .72rem;
    letter-spacing: .08em;
  }
  @media (max-width: 700px) {
    .worker-telemetry { grid-template-columns: 1fr; }
  }
</style>
