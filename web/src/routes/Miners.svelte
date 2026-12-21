<script lang="ts">
  import { minersPoller, workersPoller } from '../lib/stores';
  import { formatHashrate, formatDate, formatNumber } from '../lib/format';

  let search = $state('');
  let statusFilter = $state('all');
  let sortBy = $state('hashrate');

  const d = $derived($minersPoller.data);
  const miners = $derived(
    Object.entries(d?.miners ?? {})
      .map(([login, miner]) => ({ login, ...miner }))
  );

  const onlineCount = $derived(miners.filter((m) => !m.offline).length);
  const offlineCount = $derived(miners.filter((m) => m.offline).length);

  const visibleMiners = $derived.by(() => {
    const term = search.trim().toLowerCase();
    const filtered = miners.filter((m) => {
      const matchesSearch = !term || m.login.toLowerCase().includes(term);
      const matchesStatus =
        statusFilter === 'all' ||
        (statusFilter === 'online' && !m.offline) ||
        (statusFilter === 'offline' && m.offline);
      return matchesSearch && matchesStatus;
    });

    return filtered.sort((a, b) => {
      if (sortBy === 'name') return a.login.localeCompare(b.login);
      if (sortBy === 'activity') return b.lastBeat - a.lastBeat;
      return b.hr - a.hr;
    });
  });

  function displayLogin(login: string): string {
    return login.length > 14
      ? login.slice(0, 6) + '…' + login.slice(-6)
      : login;
  }

  const workerData = $derived($workersPoller.data);
  const publicWorkers = $derived(workerData?.workers ?? []);
</script>

<section class="hero midnight-miners">
  <div class="midnight-miners-heading">
    <span class="midnight-miners-eyebrow">MIDNIGHT NETWORK INTELLIGENCE</span>
    <h2>Miner operations</h2>
    <p>Live visibility across reported mining identities and their pool activity.</p>
  </div>
  <div class="midnight-miner-metrics">
    <div class="midnight-miner-metric">
      <span>POOL HASHRATE</span>
      <strong>{formatHashrate(d?.hashrate)}</strong>
      <small>Current reported hashrate</small>
    </div>
    <div class="midnight-miner-metric">
      <span>REPORTED MINER ACCOUNTS</span>
      <strong>{formatNumber(d?.minersTotal, '0')}</strong>
      <small>{formatNumber(onlineCount, "0")} online · {formatNumber(offlineCount, "0")} offline</small>
    </div>
  </div>
</section>

<section class="midnight-registry" aria-label="Public miner account registry">
  <div class="midnight-registry-heading">
    <div>
      <h3 class="midnight-miners-section-title">Live miner registry</h3>
      <p>Each entry represents a reported mining account, not a physical device.</p>
    </div>
    <span class="midnight-registry-updated">
      {#if $minersPoller.updatedAt}
        UPDATED {new Date($minersPoller.updatedAt).toLocaleTimeString()}
      {:else}
        WAITING FOR TELEMETRY
      {/if}
    </span>
  </div>

  <div class="midnight-registry-controls">
    <label class="midnight-registry-search">
      <span>SEARCH ACCOUNT</span>
      <input bind:value={search} placeholder="Enter wallet or login…" autocomplete="off" />
    </label>
    <label>
      <span>STATUS</span>
      <select bind:value={statusFilter}>
        <option value="all">All accounts</option>
        <option value="online">Online only</option>
        <option value="offline">Offline only</option>
      </select>
    </label>
    <label>
      <span>SORT BY</span>
      <select bind:value={sortBy}>
        <option value="hashrate">Highest hashrate</option>
        <option value="activity">Recent activity</option>
        <option value="name">Account name</option>
      </select>
    </label>
  </div>

  {#if visibleMiners.length}
    <div class="midnight-registry-result-count">
      Showing {visibleMiners.length} of {miners.length} reported accounts
    </div>
    <div class="table-wrap">
      <table class="data">
        <thead>
          <tr><th>Account</th><th>Status</th><th>Hashrate</th><th>Last Activity</th></tr>
        </thead>
        <tbody>
          {#each visibleMiners as m (m.login)}
            <tr class={m.offline ? 'warning' : 'success'}>
              <td>
                <a class="hash" href={'#/account/' + encodeURIComponent(m.login)}
                   title={m.login}>{displayLogin(m.login)}</a>
              </td>
              <td>
                <span class="midnight-worker-state" class:offline={m.offline} class:online={!m.offline}>
                  <i></i>{m.offline ? 'OFFLINE' : 'ONLINE'}
                </span>
              </td>
              <td>{formatHashrate(m.hr)}</td>
              <td>{formatDate(m.lastBeat)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else}
    <div class="midnight-miners-empty">
      <strong>{miners.length ? 'No matching accounts' : 'No miners currently reported'}</strong>
      <p>{miners.length ? 'Try another search or status filter.' : 'Miner activity will appear here when workers report to the pool.'}</p>
    </div>
  {/if}
</section>

<section class="midnight-public-workers" aria-label="Privacy-safe public worker telemetry">
  <div class="midnight-public-workers-heading">
    <div>
      <span class="midnight-public-workers-eyebrow">PUBLIC WORKER TELEMETRY</span>
      <h3>Connected worker intelligence</h3>
      <p>Individual mining devices, represented by privacy-safe identifiers. Wallet accounts and raw worker names are never displayed here.</p>
    </div>
    <span class="midnight-public-workers-updated">
      {#if $workersPoller.updatedAt}
        UPDATED {new Date($workersPoller.updatedAt).toLocaleTimeString()}
      {:else}
        WAITING FOR TELEMETRY
      {/if}
    </span>
  </div>

  <div class="midnight-public-worker-metrics">
    <div>
      <span>PUBLIC WORKERS</span>
      <strong>{formatNumber(workerData?.workersTotal, '0')}</strong>
      <small>Distinct reported devices</small>
    </div>
    <div>
      <span>ONLINE</span>
      <strong>{formatNumber(workerData?.workersOnline, '0')}</strong>
      <small>Currently active</small>
    </div>
    <div>
      <span>OFFLINE</span>
      <strong>{formatNumber(workerData?.workersOffline, '0')}</strong>
      <small>Not recently active</small>
    </div>
    <div>
      <span>WORKER HASHRATE</span>
      <strong>{formatHashrate(workerData?.currentHashrate)}</strong>
      <small>Current worker telemetry</small>
    </div>
  </div>

  {#if publicWorkers.length}
    <div class="midnight-public-worker-count">
      Showing {publicWorkers.length} public worker records
    </div>
    <div class="table-wrap midnight-public-worker-table">
      <table class="data">
        <thead>
          <tr>
            <th>Worker ID</th>
            <th>Status</th>
            <th>Current Hashrate</th>
            <th>Long-window Hashrate</th>
            <th>Last Activity</th>
          </tr>
        </thead>
        <tbody>
          {#each publicWorkers as worker (worker.id)}
            <tr>
              <td>
                <span class="midnight-public-worker-id" title={worker.id}>{worker.label}</span>
              </td>
              <td>
                <span class="midnight-worker-state" class:offline={worker.offline} class:online={!worker.offline}>
                  <i></i>{worker.offline ? 'OFFLINE' : 'ONLINE'}
                </span>
              </td>
              <td>{formatHashrate(worker.hr)}</td>
              <td>{formatHashrate(worker.hr2)}</td>
              <td>{formatDate(worker.lastBeat)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else}
    <div class="midnight-public-worker-empty">
      <strong>{workerData ? 'No public worker activity yet' : 'Worker telemetry initializing'}</strong>
      <p>{workerData ? 'Worker records will appear when mining activity is available.' : 'The public worker feed is waiting for its first successful update.'}</p>
    </div>
  {/if}
</section>

<style>
  .midnight-public-workers {
    margin-top: 2rem;
    padding: clamp(1.1rem, 3vw, 1.8rem);
    border: 1px solid rgba(130, 165, 205, 0.16);
    border-radius: 16px;
    background: linear-gradient(145deg, rgba(16, 29, 47, 0.72), rgba(8, 16, 29, 0.82));
  }

  .midnight-public-workers-heading {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 1rem;
    margin-bottom: 1.4rem;
  }

  .midnight-public-workers-eyebrow {
    color: #8baed2;
    font-size: 0.68rem;
    font-weight: 700;
    letter-spacing: 0.16em;
  }

  .midnight-public-workers-heading h3 {
    margin: 0.45rem 0;
    font-size: clamp(1.2rem, 2.5vw, 1.65rem);
  }

  .midnight-public-workers-heading p,
  .midnight-public-worker-empty p {
    max-width: 650px;
    margin: 0;
    color: #9aabc0;
    font-size: 0.88rem;
    line-height: 1.6;
  }

  .midnight-public-workers-updated {
    flex-shrink: 0;
    color: #8baed2;
    font-size: 0.65rem;
    letter-spacing: 0.1em;
  }

  .midnight-public-worker-metrics {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 0.75rem;
    margin-bottom: 1.3rem;
  }

  .midnight-public-worker-metrics > div {
    min-width: 0;
    padding: 0.9rem;
    border: 1px solid rgba(130, 165, 205, 0.12);
    border-radius: 10px;
    background: rgba(4, 12, 23, 0.42);
  }

  .midnight-public-worker-metrics span,
  .midnight-public-worker-metrics small {
    display: block;
    color: #91a3b9;
    font-size: 0.68rem;
  }

  .midnight-public-worker-metrics span {
    letter-spacing: 0.08em;
  }

  .midnight-public-worker-metrics strong {
    display: block;
    margin: 0.45rem 0 0.25rem;
    color: #e4edf8;
    font-size: clamp(1.15rem, 2.5vw, 1.65rem);
    overflow-wrap: anywhere;
  }

  .midnight-public-worker-count {
    margin-bottom: 0.7rem;
    color: #91a3b9;
    font-size: 0.78rem;
  }

  .midnight-public-worker-table {
    overflow-x: auto;
  }

  .midnight-public-worker-table table {
    min-width: 690px;
  }

  .midnight-public-worker-id {
    color: #c4d8ef;
    font-family: monospace;
    letter-spacing: 0.03em;
  }

  .midnight-public-worker-empty {
    padding: 1.5rem 0.5rem;
    color: #dce8f5;
  }

  .midnight-public-worker-empty strong {
    display: block;
    margin-bottom: 0.4rem;
  }

  @media (max-width: 700px) {
    .midnight-public-workers-heading {
      flex-direction: column;
    }

    .midnight-public-worker-metrics {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
</style>

