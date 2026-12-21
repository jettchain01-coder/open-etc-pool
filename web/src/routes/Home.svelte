<script lang="ts">
  import Icon from '../lib/Icon.svelte';
  import Chart from '../lib/Chart.svelte';
  import { config } from '../lib/config';
  import { statsPoller, minersPoller } from '../lib/stores';
  import {
    formatHashrate,
    formatNumber,
    formatPercent,
    formatRelative,
    metricPrefix,
    secondsToMs
  } from '../lib/format';

  const stats = $derived($statsPoller.data);
  const miners = $derived($minersPoller.data);
  const minerHashrate = $derived(miners?.hashrate);
  const minerTelemetryState = $derived(
    !$minersPoller.data ? 'waiting' : $minersPoller.error ? 'delayed' : 'live'
  );
  const telemetryUpdatedAt = $derived($statsPoller.updatedAt);
  const telemetryState = $derived(
    !$statsPoller.data ? 'waiting' : $statsPoller.error ? 'delayed' : 'live'
  );

  const bestNode = $derived.by(() => {
    const nodes = stats?.nodes ?? [];
    let best = nodes[0];
    for (const n of nodes) {
      if (Number(n.height) > Number(best?.height ?? 0)) best = n;
    }
    return best;
  });

  const height = $derived(Number(bestNode?.height ?? 0));
  const difficulty = $derived(Number(bestNode?.difficulty ?? 0));
  const networkHashrate = $derived(difficulty / ($config.blockTime || 1));
  const roundShares = $derived(Number(stats?.stats?.roundShares ?? 0));
  const roundVariance = $derived(difficulty ? roundShares / difficulty : 0);
  const lastBlockFound = $derived(Number(stats?.stats?.lastBlockFound ?? 0));
  const hasNodeTelemetry = $derived(Boolean(bestNode));
  const hasNetworkDifficulty = $derived(difficulty > 0);

  // React only to genuine changes in the received telemetry.
  let previousTelemetry: {
    poolHashrate: unknown;
    miners: unknown;
    minerHashrate: unknown;
    height: number;
    difficulty: number;
    roundShares: number;
  } | null = null;

  let changedMetrics = $state<Record<string, boolean>>({});
  let metricChangeTimer: ReturnType<typeof setTimeout> | undefined;

  $effect(() => {
    if (!stats) return;

    const current = {
      poolHashrate: stats.hashrate ?? null,
      miners: stats.minersTotal ?? null,
      minerHashrate: minerHashrate ?? null,
      height,
      difficulty,
      roundShares
    };

    if (previousTelemetry) {
      const changed: Record<string, boolean> = {};

      for (const key of Object.keys(current) as (keyof typeof current)[]) {
        if (current[key] !== previousTelemetry[key]) changed[key] = true;
      }

      if (Object.keys(changed).length) {
        changedMetrics = changed;
        if (metricChangeTimer) clearTimeout(metricChangeTimer);

        metricChangeTimer = setTimeout(() => {
          changedMetrics = {};
          metricChangeTimer = undefined;
        }, 1100);
      }
    }

    previousTelemetry = current;
  });


  let login = $state(
    typeof localStorage !== 'undefined'
      ? (localStorage.getItem('login') ?? '')
      : ''
  );
  let lookupError = $state('');

  function lookup(e: Event) {
    e.preventDefault();
    const l = login.trim().toLowerCase();

    if (!/^0x[a-f0-9]{40}$/.test(l)) {
      lookupError = 'Enter a valid 42-character Ethereum Classic wallet address.';
      return;
    }

    lookupError = '';
    localStorage.setItem('login', l);
    location.hash = '#/account/' + encodeURIComponent(l);
  }
</script>

<!-- MIDNIGHT-2030-HOME-STRUCTURE -->
{#if !stats && $statsPoller.error}
  <div class="home-alert" role="status">
    <span class="alert-mark">!</span>
    <div>
      <strong>Pool telemetry temporarily unavailable</strong>
      <p>The statistics endpoint is not responding. Mining services are separate from this website.</p>
    </div>
  </div>
{/if}

<div class="midnight-home">
  <header class="mh-masthead" aria-label="Network edition">
    <div class="mh-masthead-right">
      <span class="mh-network"><i></i>{ $config.network }</span>
      <span class="mh-edition">NETWORK INTELLIGENCE / 2030</span>
    </div>
  </header>

  <section class="mh-hero">
    <div class="mh-hero-copy">
      <div class="mh-eyebrow"><span>01</span> INDEPENDENT BY DESIGN</div>
      <h1>Mining intelligence.<br /><em>Built to endure.</em></h1>
      <p class="mh-intro">
        Independent Ethereum Classic mining infrastructure.
        Engineered for transparency, operational resilience and the long horizon.
      </p>
      <div class="mh-actions">
        <a class="mh-button mh-button-primary" href="#/help">
          Connect a miner <span>↗</span>
        </a>
        <a class="mh-button mh-button-secondary" href="#/blocks">
          Explore the network <span>→</span>
        </a>
      </div>
      <div class="mh-hero-meta">
        <span>ETC MAINNET</span><b></b><span>ETCHASH</span><b></b><span>CHAIN ID 61</span>
      </div>
    </div>

    <aside class="mh-status-card">
      <div class="mh-status-top">
        <span>NETWORK OPERATIONS</span>
        <span class="mh-status">
          <i style:background={telemetryState === 'live' ? '#8db79a' : telemetryState === 'waiting' ? '#b1a17d' : '#c48a78'} style:box-shadow={telemetryState === 'live' ? '0 0 10px #8db79a66' : 'none'}></i>{telemetryState === 'live' ? 'TELEMETRY LIVE' : telemetryState === 'waiting' ? 'AWAITING DATA' : 'TELEMETRY DELAYED'}
        </span>
      </div>
      <div class="mh-status-divider"></div>
      <div class="mh-primary-label">POOL COMPUTE POWER</div>
      <div class="mh-primary-value">{stats ? formatHashrate(stats.hashrate) : '—'}</div>
      <div class="mh-primary-caption">Reported pool hashrate</div>
      <div class="mh-status-grid">
        <div>
          <span>CONNECTED MINERS</span>
          <strong>{stats ? formatNumber(stats.minersTotal) : '—'}</strong>
        </div>
        <div>
          <span>NETWORK HEIGHT</span>
          <strong>{hasNodeTelemetry ? formatNumber(height) : '—'}</strong>
        </div>
      </div>
      <div class="mh-status-bottom">
        <span>TELEMETRY SOURCE</span>
        <span>{telemetryState === 'live' ? 'SOURCE CONNECTED' : telemetryState === 'waiting' ? 'AWAITING SOURCE' : 'SOURCE DELAYED'}</span>
      </div>
    </aside>
    <div class="mh-hero-index">M / 001</div>
  </section>

  <section class="mh-intelligence" aria-labelledby="mh-intelligence-title">
    <div class="mh-section-heading">
      <div>
        <div class="mh-eyebrow"><span>02</span> LIVE NETWORK OBSERVATION</div>
        <h2 id="mh-intelligence-title">Operational intelligence</h2>
      </div>
      <p>Measured signals from the pool and its connected network sources.</p>
    </div>

    <div class="mh-metrics">
            <article class="mh-metric mh-metric-featured">
              <span class="mh-metric-label">MINER TELEMETRY</span>
              <strong>{minerHashrate != null ? formatHashrate(minerHashrate) : '—'}</strong>
              <small>{minerTelemetryState === 'live' ? 'Miner endpoint reporting' : minerTelemetryState === 'waiting' ? 'Awaiting miner data' : 'Miner data delayed'}</small>
            </article>
            <article class="mh-metric">
              <span class="mh-metric-label">NETWORK DIFFICULTY</span>
              <strong>{hasNetworkDifficulty ? formatNumber(difficulty) : '—'}</strong>
              <small>{hasNetworkDifficulty ? 'Reported by the selected node' : 'Node difficulty unavailable'}</small>
            </article>
            <article class="mh-metric">
              <span class="mh-metric-label">EST. NETWORK HASHRATE</span>
              <strong>{hasNetworkDifficulty ? formatHashrate(networkHashrate) : '—'}</strong>
              <small>Derived from difficulty and target block time</small>
            </article>
            <article class="mh-metric">
              <span class="mh-metric-label">BLOCK UNLOCKER</span>
              <strong>{$config.unlockerEnabled ? 'ENABLED' : 'DISABLED'}</strong>
              <small>Runtime configuration</small>
            </article>
            <article class="mh-metric">
              <span class="mh-metric-label">PAYOUT PROCESSING</span>
              <strong>{$config.payoutsEnabled ? 'ENABLED' : 'DISABLED'}</strong>
              <small>Runtime configuration</small>
            </article>
            <article class="mh-metric">
              <span class="mh-metric-label">NODE TELEMETRY</span>
              <strong>{telemetryState === 'live' ? 'REPORTING' : telemetryState === 'waiting' ? 'WAITING' : 'DELAYED'}</strong>
              <small>{hasNodeTelemetry ? 'Node data received' : 'No node data available'}</small>
            </article>
          </div><div class="mh-signals">
      <div class="mh-signals-title">
        <span class="mh-eyebrow"><span>03</span> POOL CONDITIONS</span>
        <span class="mh-signals-note">OPERATIONAL SIGNALS</span>
      </div>
      <div class="mh-signal-grid">
        <div><span>POOL FEE</span><strong>{formatPercent($config.poolFee)}</strong></div>
        <div><span>PAYOUT THRESHOLD</span><strong>{$config.payoutThreshold.trim() || "NOT CONFIGURED"}</strong></div>
        <div><span>ROUND SHARES</span><strong>{stats ? formatNumber(roundShares) : '—'}</strong></div>
        <div><span>ROUND VARIANCE</span><strong>{stats ? formatPercent(roundVariance) : '—'}</strong></div>
        <div><span>LAST BLOCK FOUND</span><strong>{lastBlockFound ? formatRelative(lastBlockFound) : '—'}</strong></div>
      </div>
    </div>
  </section>

  <section class="mh-workspace">
    <article class="mh-chart-panel">
      <div class="mh-panel-heading">
        <div>
          <div class="mh-eyebrow"><span>04</span> COMPUTE HISTORY</div>
          <h2>Pool performance</h2>
        </div>
        <span class="mh-panel-tag">24 HOUR VIEW</span>
      </div>
      {#if stats?.poolCharts?.length}
        <div class="mh-chart-wrap">
          <Chart points={stats.poolCharts} value={(p) => p.hashrate} format={formatHashrate} label="Pool Hash Rate (24h)" />
        </div>
      {:else}
        <div class="mh-chart-empty">
          <span class="mh-empty-mark">M</span>
          <strong>Performance history is being collected</strong>
          <p>Historical pool data will appear here when available.</p>
        </div>
      {/if}
      <div class="mh-panel-foot">
        <span>POOL-SOURCED PERFORMANCE DATA</span>
        <span>{telemetryState === 'live' ? 'CONNECTED' : 'DATA NOT CURRENTLY AVAILABLE'}</span>
      </div>
    </article>

    <article class="mh-account-panel">
      <div class="mh-eyebrow"><span>05</span> MINER WORKSPACE</div>
      <h2>Your mining account.</h2>
      <p class="mh-account-intro">
        Access your individual mining performance, worker activity and payout information using your ETC wallet address.
      </p>
      <form class="mh-lookup" onsubmit={lookup}>
        <label for="mh-wallet">ETC WALLET ADDRESS</label>
        <input
          id="mh-wallet"
          type="text"
          bind:value={login}
          placeholder="0x..."
          autocomplete="off"
          spellcheck="false"
          autocapitalize="off"
        />
        {#if lookupError}
          <p class="mh-lookup-error" role="alert">{lookupError}</p>
        {/if}
        <button type="submit" class="mh-button mh-button-primary">
          Open miner dashboard <span>↗</span>
        </button>
      </form>
      <div class="mh-privacy">
        <span class="mh-privacy-icon">◇</span>
        <p>Your wallet address is used to locate public pool account data. Never enter a seed phrase or private key.</p>
      </div>
    </article>
  </section>

  <section class="mh-gateway">
    <div class="mh-gateway-copy">
      <div class="mh-eyebrow"><span>06</span> MINING GATEWAY</div>
      <h2>Your hashrate.<br /><em>Our infrastructure.</em></h2>
      <p>Connect compatible Etchash mining software to the MIDNIGHT Stratum gateway. Start with the connection guide for configuration and worker setup.</p>
      <a href="#/help" class="mh-gateway-link">Read miner connection guide <span>↗</span></a>
    </div>
    <div class="mh-endpoint">
      <span class="mh-endpoint-label">STRATUM ENDPOINT</span>
      <strong>{`${$config.stratumHost}:${$config.stratumPort}`}</strong>
      <span class="mh-endpoint-sub">ETHEREUM CLASSIC / ETCHASH</span>
      <div class="mh-endpoint-rule"></div>
      <div class="mh-endpoint-foot">
        <span>PROTOCOL</span><b>STANDARD STRATUM</b>
      </div>
    </div>
  </section>

  {#if $config.network?.toLowerCase().includes('mordor')}
    <div class="mh-testnet-notice">
      <strong>TEST NETWORK</strong>
      <span>This pool is configured for Mordor. Mining rewards and network data are not Ethereum Classic Mainnet.</span>
    </div>
  {/if}

  <footer class="mh-footer">
    <div class="mh-footer-brand">
      <span class="mh-footer-mark">M</span>
      <div><strong>MIDNIGHT</strong><small>INDEPENDENT MINING INFRASTRUCTURE</small></div>
    </div>
    <p>Built for operational clarity, independent participation and long-term reliability.</p>
    <div class="mh-footer-meta">
      <span>{ $config.network }</span>
      <span>ETCHASH</span>
      <span>TELEMETRY {telemetryState === 'live' ? 'CONNECTED' : telemetryState === 'waiting' ? 'PENDING' : 'DELAYED'}</span>
    </div>
  </footer>
</div>

<style>
  :global(main.container.page:has(.midnight-home)) {
    width: min(100% - 48px, 1560px);
    max-width: 1560px;
    padding: 0;
    margin-inline: auto;
  }

  .midnight-home {
    --mh-ink: #132433;
    --mh-ink-soft: #263b4a;
    --mh-muted: #71818c;
    --mh-line: #d8e0e3;
    --mh-paper: #f3f6f5;
    --mh-white: #fff;
    --mh-blue: #8ca7b5;
    --mh-gold: #b49d75;
    color: var(--mh-ink);
    width: 100%;
    padding: 12px 0 34px;
    font-family: inherit;
  }

  .midnight-home * { box-sizing: border-box; }
  .mh-masthead { min-height: 76px; display:flex; align-items:center; justify-content:space-between; border-bottom:1px solid var(--mh-line); }


  .mh-footer-mark { width:39px; height:39px; display:grid; place-items:center; border:1px solid #aab7bf; color:var(--mh-ink); font-family:Georgia,serif; font-size:25px; font-style:italic; }
  .mh-footer-brand div { display:flex; flex-direction:column; gap:4px; }
  .mh-footer-brand strong { font-size:15px; letter-spacing:.2em; font-weight:750; }
  .mh-footer-brand small { font-size:8px; letter-spacing:.16em; color:var(--mh-muted); }
  .mh-masthead-right { display:flex; align-items:center; gap:26px; }
  .mh-network { display:flex; align-items:center; gap:9px; font-size:10px; font-weight:700; letter-spacing:.12em; text-transform:uppercase; }
  .mh-network i,.mh-status i { width:7px; height:7px; border-radius:50%; background:#789a86; display:inline-block; }
  .mh-edition { font-size:9px; color:var(--mh-muted); letter-spacing:.15em; }
  .mh-hero { position:relative; display:grid; grid-template-columns:minmax(0,1.3fr) minmax(330px,.7fr); gap:7%; align-items:center; padding:76px 5.5% 78px; color:#edf3f5; background:linear-gradient(118deg,#0c1b28 0%,#142b3b 58%,#1a3445 100%); border:1px solid #203a4b; overflow:hidden; }
  .mh-hero:after { content:""; position:absolute; width:490px; height:490px; border:1px solid rgba(160,190,205,.13); border-radius:50%; right:20%; top:-330px; box-shadow:0 0 0 44px rgba(160,190,205,.025),0 0 0 88px rgba(160,190,205,.025); pointer-events:none; }
  .mh-hero-copy,.mh-status-card { padding:25px 26px 19px; color:#edf2f4; background:linear-gradient(145deg,#102231,#0b1924); border:1px solid #ffffff20; box-shadow:0 22px 55px rgba(0,0,0,.24); }
  .mh-eyebrow { display:flex; align-items:center; gap:11px; color:#8397a3; font-size:9px; font-weight:750; letter-spacing:.19em; }
  .mh-eyebrow span { color:var(--mh-gold); font-family:Georgia,serif; font-size:13px; letter-spacing:0; }
  .mh-hero h1 { margin:25px 0 18px; color:#f1f5f6; font-size:clamp(42px,5.4vw,76px); line-height:1.04; letter-spacing:-.065em; font-weight:650; }
  .mh-hero h1 em,.mh-gateway h2 em { color:#a8bfca; font-family:Georgia,serif; font-weight:400; }
  .mh-intro { max-width:510px; margin:0; color:#b4c2c9; font-size:15px; line-height:1.85; }
  .mh-actions { display:flex; flex-wrap:wrap; gap:11px; margin-top:30px; }
  .mh-button { min-height:47px; padding:0 18px; display:inline-flex; justify-content:center; align-items:center; gap:22px; text-decoration:none; border:1px solid transparent; cursor:pointer; font:inherit; font-size:11px; font-weight:700; letter-spacing:.025em; transition:background .2s,border-color .2s,transform .2s; }
  .mh-button:hover { transform:translateY(-1px); }
  .mh-button-primary { color:#fff; background:#29485b; border-color:#476477; }
  .mh-button-primary:hover { background:#36596e; border-color:#668596; }
  .mh-button-secondary { color:#dce7eb; border-color:#506777; background:#ffffff08; }
  .mh-button-secondary:hover { border-color:#9bb2bd; background:#ffffff0c; }
  .mh-button span { font-size:15px; }
  .mh-hero-meta { display:flex; align-items:center; gap:12px; margin-top:39px; color:#a5b5bd; font-size:8px; font-weight:700; letter-spacing:.16em; }
  .mh-hero-meta b { width:3px; height:3px; border-radius:50%; background:var(--mh-gold); }
  .mh-status-card { padding:25px 26px 19px; color:#edf2f4; background:#142636; box-shadow:0 20px 48px rgba(17,35,48,.12); }
  .mh-status-top { display:flex; justify-content:space-between; align-items:center; gap:10px; font-size:8px; letter-spacing:.16em; color:#9cabb4; }
  .mh-status { display:flex; align-items:center; gap:7px; font-size:8px; white-space:nowrap; }
  .mh-status-divider { height:1px; background:#ffffff1b; margin:19px 0 25px; }
  .mh-primary-label,.mh-metric-label { color:#9aabb5; font-size:8px; letter-spacing:.16em; font-weight:700; }
  .mh-primary-value { margin-top:9px; font-size:clamp(34px,4vw,53px); line-height:1.15; letter-spacing:-.055em; font-weight:550; font-variant-numeric:tabular-nums; }
  .mh-primary-caption { margin-top:6px; color:#93a3ad; font-size:10px; }
  .mh-status-grid { display:grid; grid-template-columns:1fr 1fr; gap:15px; padding:22px 0 20px; margin-top:22px; border-top:1px solid #ffffff1b; border-bottom:1px solid #ffffff1b; }
  .mh-status-grid div { display:flex; flex-direction:column; gap:8px; }
  .mh-status-grid span,.mh-status-bottom { color:#94a5af; font-size:8px; letter-spacing:.12em; }
  .mh-status-grid strong { font-size:21px; font-weight:550; font-variant-numeric:tabular-nums; }
  .mh-status-bottom { display:flex; justify-content:space-between; gap:10px; padding-top:17px; }
  .mh-status-bottom span:last-child { color:#b6c5cc; }
  .mh-hero-index { position:absolute; right:5.5%; bottom:18px; color:#9aa8ae; font-family:Georgia,serif; font-size:11px; letter-spacing:.13em; }
  .mh-intelligence { padding:67px 2.5% 0; }
  .mh-section-heading,.mh-panel-heading { display:flex; justify-content:space-between; align-items:end; gap:25px; }
  .mh-section-heading h2,.mh-panel-heading h2,.mh-account-panel h2 { margin:12px 0 0; font-size:27px; letter-spacing:-.045em; font-weight:650; }
  .mh-section-heading>p { max-width:300px; margin:0 0 3px; color:var(--mh-muted); font-size:11px; line-height:1.7; }
  .mh-metrics { display:grid; grid-template-columns:repeat(3,minmax(0,1fr)); margin-top:28px; border-top:1px solid var(--mh-line); border-left:1px solid var(--mh-line); }
  .mh-metric { min-height:123px; padding:21px 23px; border-right:1px solid var(--mh-line); border-bottom:1px solid var(--mh-line); display:flex; flex-direction:column; align-items:flex-start; gap:8px; }
  .mh-metric-featured { background:#edf2f2; border-top:2px solid #8da8b6; }
  .mh-metric strong { font-size:26px; font-weight:600; letter-spacing:-.04em; font-variant-numeric:tabular-nums; }
  .mh-metric small { color:var(--mh-muted); font-size:9px; }
  .mh-metric-label { color:#778894; }
  .mh-signals { margin-top:39px; padding:20px 23px 23px; background:#edf1f0; border:1px solid #e0e6e5; }
  .mh-signals-title { display:flex; justify-content:space-between; align-items:center; gap:12px; }
  .mh-signals-note { color:#8b989f; font-size:8px; letter-spacing:.14em; }
  .mh-signal-grid { display:grid; grid-template-columns:repeat(5,minmax(0,1fr)); gap:14px; margin-top:22px; }
  .mh-signal-grid div { display:flex; flex-direction:column; gap:9px; min-width:0; }
  .mh-signal-grid span { color:#82909a; font-size:8px; letter-spacing:.12em; }
  .mh-signal-grid strong { color:#263746; font-size:13px; font-weight:650; overflow-wrap:anywhere; }
  .mh-workspace { display:grid; grid-template-columns:minmax(0,1.2fr) minmax(300px,.8fr); gap:20px; padding:61px 2.5% 0; }
  .mh-chart-panel,.mh-account-panel { padding:27px; background:#eef2f1; border-color:#d5dfe1; }
  .mh-chart-panel { padding:25px 26px 17px; }
  .mh-panel-heading { align-items:center; }
  .mh-panel-heading h2 { font-size:23px; }
  .mh-panel-tag { padding:7px 9px; border:1px solid var(--mh-line); color:#71818d; font-size:8px; letter-spacing:.13em; white-space:nowrap; }
  .mh-chart-wrap { margin:22px -7px 0; min-height:200px; }
  .mh-chart-empty { min-height:220px; display:flex; flex-direction:column; justify-content:center; align-items:center; text-align:center; gap:9px; }
  .mh-empty-mark { width:38px; height:38px; display:grid; place-items:center; border:1px solid #d9e0e2; color:#8197a4; font-family:Georgia,serif; font-size:23px; font-style:italic; }
  .mh-chart-empty strong { font-size:12px; }
  .mh-chart-empty p { margin:0; color:var(--mh-muted); font-size:10px; }
  .mh-panel-foot { display:flex; justify-content:space-between; gap:10px; padding-top:15px; border-top:1px solid var(--mh-line); color:#82909a; font-size:7px; letter-spacing:.12em; }
  .mh-account-panel { padding:27px; background:#f4f6f5; }
  .mh-account-panel h2 { margin-top:15px; font-size:30px; }
  .mh-account-intro { max-width:340px; margin:12px 0 24px; color:#6d7c87; font-size:11px; line-height:1.8; }
  .mh-lookup { display:flex; flex-direction:column; gap:10px; }
  .mh-lookup label { color:#72828d; font-size:8px; font-weight:750; letter-spacing:.14em; }
  .mh-lookup input { width:100%; min-width:0; height:46px; padding:0 13px; border:1px solid #d1dadd; border-radius:0; background:#fff; color:var(--mh-ink); font:inherit; font-size:12px; outline:none; }
  .mh-lookup input:focus { border-color:#829aaa; box-shadow:0 0 0 2px #829aaa20; }
  .mh-lookup .mh-button { width:100%; margin-top:2px; }
  .mh-lookup-error { margin:0; color:#a3443d; font-size:10px; }
  .mh-privacy { display:flex; align-items:flex-start; gap:10px; margin-top:20px; padding-top:17px; border-top:1px solid #dce2e3; }
  .mh-privacy-icon { color:#8c9eaa; font-size:17px; }
  .mh-privacy p { margin:0; color:#7a8992; font-size:9px; line-height:1.7; }
  .mh-gateway { display:grid; grid-template-columns:1fr minmax(300px,.8fr); align-items:center; gap:8%; margin:62px 0 0; padding:44px 6%; color:#eff3f4; background:linear-gradient(118deg,#102231,#172f40); border:1px solid #294354; }
  .mh-gateway .mh-eyebrow { color:#aab9c1; }
  .mh-gateway h2 { margin:17px 0 12px; font-size:clamp(30px,3.5vw,43px); line-height:1.12; letter-spacing:-.05em; }
  .mh-gateway h2 em { color:#a4b8c3; }
  .mh-gateway-copy>p { max-width:440px; color:#aebcc4; font-size:11px; line-height:1.8; }
  .mh-gateway-link { display:inline-flex; gap:16px; margin-top:13px; color:#fff; font-size:10px; font-weight:700; text-decoration:none; }
  .mh-gateway-link:hover { color:#b9cbd4; }
  .mh-endpoint { padding:22px; border:1px solid #ffffff32; background:#ffffff08; }
  .mh-endpoint-label,.mh-endpoint-sub,.mh-endpoint-foot { color:#9eafb8; font-size:8px; letter-spacing:.14em; }
  .mh-endpoint>strong { display:block; margin:13px 0 9px; color:#fff; font-size:clamp(17px,2vw,24px); font-weight:550; overflow-wrap:anywhere; }
  .mh-endpoint-rule { height:1px; margin:19px 0 14px; background:#ffffff25; }
  .mh-endpoint-foot { display:flex; justify-content:space-between; gap:10px; }
  .mh-endpoint-foot b { color:#dce5e9; font-size:8px; }
  .mh-testnet-notice { display:flex; gap:15px; padding:15px 18px; margin-top:20px; border:1px solid #c9b98e; background:#fbf8ef; color:#75643e; font-size:10px; line-height:1.6; }
  .mh-testnet-notice strong { white-space:nowrap; letter-spacing:.1em; }
  .mh-footer { display:grid; grid-template-columns:auto 1fr auto; align-items:center; gap:30px; padding:29px 1.5% 0; margin-top:28px; border-top:1px solid var(--mh-line); }
  .mh-footer-brand { display:flex; align-items:center; gap:11px; }
  .mh-footer-mark { width:32px; height:32px; font-size:20px; }
  .mh-footer-brand strong { font-size:12px; }
  .mh-footer-brand small { font-size:7px; }
  .mh-footer>p { max-width:320px; margin:0; color:#7a8992; font-size:9px; line-height:1.7; }
  .mh-footer-meta { display:flex; flex-wrap:wrap; justify-content:flex-end; gap:13px; color:#84919a; font-size:7px; letter-spacing:.12em; }

  @media (min-width:1500px) {
    .mh-hero { padding-block:92px; }
    .mh-intelligence { padding-top:78px; }
    .mh-workspace { padding-top:72px; }
  }
  @media (max-width:900px) {
    .mh-hero { grid-template-columns:minmax(0,1fr) minmax(280px,.8fr); gap:30px; padding-inline:4%; }
    .mh-signal-grid { grid-template-columns:repeat(3,minmax(0,1fr)); row-gap:20px; }
    .mh-workspace { grid-template-columns:1fr 1fr; }
    .mh-footer { grid-template-columns:1fr 1fr; }
    .mh-footer-meta { grid-column:1/-1; justify-content:flex-start; }
  }
  @media (max-width:640px) {
    :global(main.container.page:has(.midnight-home)) { width:calc(100% - 24px); }
    .midnight-home { padding-top:4px; }
    .mh-masthead { min-height:65px; }
    .mh-masthead-right { gap:0; }
    .mh-edition { display:none; }
    .mh-network { font-size:8px; }
    .mh-hero { grid-template-columns:1fr; gap:30px; padding:48px 22px 49px; }
    .mh-hero h1 { margin-top:20px; font-size:clamp(40px,11vw,58px); }
    .mh-intro { font-size:13px; }
    .mh-actions { gap:8px; }
    .mh-button { min-height:45px; padding-inline:13px; gap:12px; font-size:10px; }
    .mh-hero-meta { margin-top:25px; gap:8px; font-size:7px; }
    .mh-status-card { padding:21px; }
    .mh-primary-value { font-size:42px; }
    .mh-hero-index { right:22px; bottom:15px; }
    .mh-intelligence { padding:45px 0 0; }
    .mh-section-heading { align-items:flex-start; flex-direction:column; gap:10px; }
    .mh-section-heading h2 { font-size:24px; }
    .mh-section-heading>p { max-width:100%; }
    .mh-metrics { grid-template-columns:repeat(2,minmax(0,1fr)); margin-top:20px; }
    .mh-metric { min-height:111px; padding:16px 13px; }
    .mh-metric strong { font-size:22px; }
    .mh-metric small { font-size:8px; line-height:1.5; }
    .mh-metric-label { font-size:7px; }
    .mh-signals { padding:17px 14px; margin-top:24px; }
    .mh-signals-title { align-items:flex-start; flex-direction:column; }
    .mh-signal-grid { grid-template-columns:repeat(2,minmax(0,1fr)); gap:18px 12px; }
    .mh-workspace { grid-template-columns:1fr; gap:13px; padding:38px 0 0; }
    .mh-chart-panel,.mh-account-panel { padding:20px 16px; }
    .mh-panel-heading h2 { font-size:21px; }
    .mh-chart-wrap { min-height:175px; }
    .mh-account-panel h2 { font-size:27px; }
    .mh-gateway { grid-template-columns:1fr; gap:24px; margin-top:39px; padding:30px 21px; }
    .mh-gateway h2 { font-size:34px; }
    .mh-endpoint { padding:18px; }
    .mh-footer { grid-template-columns:1fr; gap:15px; padding:22px 2px 0; }
    .mh-footer-meta { grid-column:auto; justify-content:flex-start; gap:10px; }
    .mh-testnet-notice { flex-direction:column; gap:5px; }
  }
  @media (prefers-reduced-motion:reduce) {
    .mh-button { transition:none; }
    .mh-button:hover { transform:none; }
  }

  /* Unified identity: the global navigation owns the primary wordmark. */
  .mh-masthead {
    min-height: 42px;
    justify-content: flex-end;
    border-bottom: 0;
  }

  .mh-masthead-right {
    margin-left: auto;
    gap: 18px;
  }

  @media (max-width: 640px) {
    .mh-masthead {
      min-height: 36px;
    }

    .mh-masthead-right {
      gap: 12px;
    }
  }

</style>
