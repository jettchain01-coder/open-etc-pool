<script lang="ts">
  import { onMount, onDestroy } from 'svelte';
  import Icon from '../lib/Icon.svelte';
  import Chart from '../lib/Chart.svelte';
  import { config } from '../lib/config';
  import { statsPoller } from '../lib/stores';
  import { getAccount, NotFoundError } from '../lib/api';
  import type { AccountResponse } from '../lib/types';
  import {
    formatBalance,
    formatHashrate,
    formatNumber,
    formatPercent,
    formatRelative,
    formatDate,
    secondsToMs,
  } from '../lib/format';

  let { login, tab = 'workers' }: { login: string; tab?: string } = $props();

  let data = $state<AccountResponse | null>(null);
  let notFound = $state(false);
  let timer: ReturnType<typeof setInterval> | undefined;

  async function load() {
    try {
      data = await getAccount(login);
      notFound = false;
    } catch (e) {
      if (e instanceof NotFoundError) {
        notFound = true;
        data = null;
      }
      // transient errors: keep the last good data
    }
  }

  onMount(() => {
    void load();
    timer = setInterval(load, 5000);
  });
  onDestroy(() => {
    if (timer) clearInterval(timer);
  });

  const s = $derived(data?.stats ?? {});

  const poolRoundShares = $derived(Number($statsPoller.data?.stats?.roundShares ?? 0));
  const roundPercent = $derived(poolRoundShares ? Number(data?.roundShares ?? 0) / poolRoundShares : 0);

  // Next ECIP-1099 epoch switch (every 60000 blocks), as a future timestamp.
  const nextEpoch = $derived.by(() => {
    const nodes = $statsPoller.data?.nodes ?? [];
    let h = 0;
    for (const n of nodes) h = Math.max(h, Number(n.height));
    const remaining = 60000 - (h % 60000);
    return Date.now() + remaining * 1000 * ($config.blockTime || 1);
  });

  const workerEntries = $derived(Object.entries(data?.workers ?? {}));
  const apiBase = $derived($config.apiUrl.endsWith('/') ? $config.apiUrl : $config.apiUrl + '/');

  function displayLogin(value: string) {
    const address = value.trim();
    return address.length > 18
      ? address.slice(0, 8) + '…' + address.slice(-6)
      : address;
  }

  const miningState = $derived(
    workerEntries.some(([, worker]) => !worker.offline)
      ? 'ACTIVELY MINING'
      : workerEntries.length > 0
        ? 'NO RECENT ACTIVITY'
        : 'WAITING FOR WORKER DATA'
  );
</script>

{#if notFound}
  <section class="midnight-first-share" aria-live="polite">
    <p class="first-share-eyebrow">MIDNIGHT 2030 / ACCOUNT ACTIVATION</p>
    <span class="first-share-indicator"></span>
    <h1>WAITING FOR FIRST SHARE</h1>
    <p class="first-share-wallet" title={login}>{displayLogin(login)}</p>
    <p>
      This wallet does not have a mining account record yet.
      Connect your miner using this ETC address and submit a share.
      MIDNIGHT will check automatically and display your account
      telemetry when it becomes available.
    </p>
    <p class="first-share-refresh">ACCOUNT CHECK · EVERY 5 SECONDS</p>
    <nav class="first-share-actions" aria-label="Account activation actions">
      <a href="#/help">MINER CONNECTION GUIDE</a>
      <a href="#/">RETURN TO MIDNIGHT</a>
    </nav>
  </section>
{:else if data}
  <section class="hero midnight-account">
    <div class="midnight-account-topline">
      <div class="midnight-account-telemetry">
        <span class="midnight-account-live-dot"></span>
        <span>ACCOUNT TELEMETRY</span>
        <span class="midnight-account-refresh">API REFRESH · 5 SEC</span>
      </div>
      <nav class="midnight-account-actions" aria-label="Account shortcuts">
        <a href="#/blocks">BLOCK EXPLORER</a>
        <a href="#/payments">POOL PAYMENTS</a>
        <a href="#/ai">ASK JETT ↗</a>
      </nav>
    </div>
    <div class="account-address hash" title={login}>{displayLogin(login)}</div>
      <section
        class="midnight-account-status"
        class:active={miningState === 'ACTIVELY MINING'}
        class:idle={miningState === 'NO RECENT ACTIVITY'}
        aria-live="polite"
      >
        <span class="account-status-indicator"></span>
        <div>
          <strong>{miningState}</strong>
          <small>
            {#if miningState === 'ACTIVELY MINING'}
              Recent pool-recorded share activity detected.
            {:else if miningState === 'NO RECENT ACTIVITY'}
              Workers are recorded, but none currently show recent share activity.
            {:else}
              No worker telemetry is available for this account yet.
            {/if}
          </small>
        </div>
      </section>
    <div class="grid-3">
      <div class="stats">
        <div class="stat"><Icon name="cloud" /><span class="stat-label">Immature Balance</span><span class="stat-value">{formatBalance(s.immature)}</span></div>
        <div class="stat"><Icon name="bank" /><span class="stat-label">Pending Balance</span><span class="stat-value">{formatBalance(s.balance)}</span></div>
        {#if s.pending}
          <div class="stat"><Icon name="clock" /><span class="stat-label">Current Payment</span><span class="stat-value">{formatBalance(s.pending)}</span></div>
        {/if}
        <div class="stat"><Icon name="money" /><span class="stat-label">Total Paid</span><span class="stat-value">{formatBalance(s.paid)}</span></div>
      </div>

      <div class="stats">
        {#if s.lastShare}
          <div class="stat"><Icon name="clock" /><span class="stat-label">Last Share Submitted</span><span class="stat-value">{formatRelative(secondsToMs(s.lastShare))}</span></div>
        {/if}
        <div class="stat"><Icon name="gears" /><span class="stat-label">Workers Online</span><span class="stat-value">{formatNumber(data.workersOnline, '0')}</span></div>
        <div class="stat"><Icon name="gauge" /><span class="stat-label">Hashrate (30m)</span><span class="stat-value">{formatHashrate(data.currentHashrate)}</span></div>
        <div class="stat"><Icon name="gauge" /><span class="stat-label">Hashrate (3h)</span><span class="stat-value">{formatHashrate(data.hashrate)}</span></div>
      </div>

      <div class="stats">
        <div class="stat"><Icon name="height" /><span class="stat-label">Blocks Found</span><span class="stat-value">{formatNumber(s.blocksFound, '0')}</span></div>
        <div class="stat"><Icon name="send" /><span class="stat-label">Total Payments</span><span class="stat-value">{formatNumber(data.paymentsTotal, '0')}</span></div>
        <div class="stat"><Icon name="gears" /><span class="stat-label">Your Round Share</span><span class="stat-value">{formatPercent(roundPercent, 6)}</span></div>
        <div class="stat"><Icon name="clock" /><span class="stat-label">Epoch Switch</span><span class="stat-value">{formatRelative(nextEpoch)}</span></div>
      </div>
    </div>
  </section>

  {#if data.charts && data.charts.length}
    <Chart
      points={data.charts}
      value={(p) => p.hashrate}
      format={formatHashrate}
      label="Your Hash Rate (24h)" />
  {/if}

  <div class="tabs">
    <a href={'#/account/' + login} class:active={tab === 'workers'}>
      Workers
      {#if data.workersOffline > 0}<span class="badge danger">{data.workersOffline}</span>{/if}
    </a>
    <a href={'#/account/' + login + '/payouts'} class:active={tab === 'payouts'}>Payouts</a>
  </div>

  {#if tab === 'payouts'}
    {#if data.payments && data.payments.length}
      <h4>Your Latest Payouts</h4>
      <div class="table-wrap">
        <table class="data">
          <thead><tr><th>Time</th><th>Tx ID</th><th>Amount</th></tr></thead>
          <tbody>
            {#each data.payments as tx (tx.tx)}
              <tr>
                <td>{formatDate(tx.timestamp)}</td>
                <td><a class="hash" href={$config.explorerUrl + '/tx/' + tx.tx} target="_blank" rel="nofollow noreferrer">{tx.tx}</a></td>
                <td>{formatBalance(tx.amount)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else}
      <h3 class="empty">No payouts yet</h3>
    {/if}
  {:else if workerEntries.length}
    <h4>Your Workers</h4>
    <div class="table-wrap">
      <table class="data">
        <thead>
          <tr>
            <th>ID</th>
            <th>Hashrate (rough, short average)</th>
            <th>Hashrate (accurate, long average)</th>
            <th>Worker Status</th>
            <th>Last Share</th>
          </tr>
        </thead>
        <tbody>
          {#each workerEntries as [id, w] (id)}
            <tr class={w.offline ? 'warning' : 'success'}>
              <td>
                <a class="hash" href={'#/account/' + encodeURIComponent(login) + '/worker/' + encodeURIComponent(id)}>{id}</a>
              </td>
              <td>{formatHashrate(w.hr)}</td>
              <td>{formatHashrate(w.hr2)}</td>
              <td><span class="midnight-worker-state" class:offline={w.offline} class:online={!w.offline}>
                <i></i>{w.offline ? 'OFFLINE' : 'ONLINE'}
              </span></td>
              <td>{formatRelative(secondsToMs(w.lastBeat))}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <div class="alert alert-info">
      Hashrate is smoothed over two windows: a short one (~30 min) and a long one (~3 h). A worker is
      flagged offline when it hasn't submitted a share for half the short window.
    </div>
    <div class="alert alert-info">
      Your bulk stats JSON API URL:
      <a class="hash" href={apiBase + 'api/accounts/' + login} target="_blank" rel="noreferrer">{apiBase}api/accounts/{login}</a>
    </div>
  {:else}
    <h3 class="empty">No workers online</h3>
  {/if}
{:else}
  <p class="loading">Loading account…</p>
{/if}
