<script lang="ts">
  import { onMount } from 'svelte';
  import { config } from '../lib/config';
  import { getStats, getMiners, getAccount, NotFoundError } from '../lib/api';
  import type { StatsResponse, MinersResponse } from '../lib/types';

  let wallet = $state('');
  let selectedMiner = $state<'lolminer' | 'nanominer' | ''>('');
  let copyMessage = $state('');

  const mordorFlag = $derived(
    $config.network === 'mordor' ? ' --ecip1099-activation 84' : ''
  );
  const endpoint = $derived($config.stratumHost + ':' + $config.stratumPort);
  const walletValue = $derived(wallet.trim() || 'YOUR_ETC_ADDRESS');
  const walletValid = $derived(/^0x[a-fA-F0-9]{40}$/.test(wallet.trim()));

  let shareState = $state<'idle' | 'checking' | 'pending' | 'verified' | 'error'>('idle');
  let firstShareAt = $state<number | null>(null);
  let verifiedAddress = '';

  async function verifyFirstShare() {
    if (!walletValid || shareState === 'checking') return;

    const address = wallet.trim().toLowerCase();
    if (shareState === 'verified' && verifiedAddress === address) return;

    localStorage.setItem('login', address);
    shareState = 'checking';
    firstShareAt = null;

    try {
      const account = await getAccount(address);
      if (wallet.trim().toLowerCase() !== address) return;

      const timestamp = Number(account.stats?.lastShare ?? 0);

      if (Number.isFinite(timestamp) && timestamp > 0) {
        firstShareAt = timestamp;
        verifiedAddress = address;
        shareState = 'verified';
      } else {
        verifiedAddress = '';
        shareState = 'pending';
      }
    } catch (error) {
      if (wallet.trim().toLowerCase() !== address) return;
      verifiedAddress = '';
      shareState = error instanceof NotFoundError ? 'pending' : 'error';
    }
  }

  const firstShareDate = $derived(
    firstShareAt ? new Date(firstShareAt * 1000).toLocaleString() : ''
  );


  function askJett() {
    const miner = selectedMiner === 'lolminer' ? 'lolMiner' : selectedMiner === 'nanominer' ? 'nanominer' : 'not selected';
    const walletStatus = !wallet.trim()
      ? 'not entered'
      : walletValid ? 'valid address format' : 'invalid address format';

    window.dispatchEvent(new CustomEvent<string>('midnight:jett', {
      detail: `Help me configure ${miner} for Ethereum Classic Etchash mining on MIDNIGHT POOL. Pool endpoint: ${endpoint}. Wallet address status: ${walletStatus}. The visitor has not necessarily connected a miner. Do not assume a live connection. Guide me through the appropriate next step and troubleshooting.`
    }));
  }

  const setupText = $derived.by(() => {
    if (!selectedMiner) return 'Choose your mining software above to generate your configuration.';
    if (selectedMiner === 'nanominer') {
      return `[Etchash]
wallet = ${walletValue}
coin = ETC
pool1 = ${endpoint}`;
    }

    return `./lolMiner --pool ${endpoint} --user ${walletValue} -c ETC${mordorFlag} --ethstratum=ETHPROXY`;
  });

  async function copySetup() {
    if (!selectedMiner) {
      copyMessage = 'Choose your mining software before copying.';
      return;
    }
    if (selectedMiner === 'nanominer' && $config.network === 'mordor') {
      copyMessage = 'nanominer setup is available for ETC Mainnet only.';
      return;
    }
    if (!walletValid) {
      copyMessage = 'Enter a valid ETC wallet address before copying.';
      return;
    }
    try {
      if (!navigator.clipboard?.writeText) {
        copyMessage = 'Clipboard unavailable. Select and copy the setup text.';
        return;
      }
      await navigator.clipboard.writeText(setupText);
      copyMessage = 'Setup copied successfully.';
    } catch {
      copyMessage = 'Copy failed. Select and copy the setup text.';
    }
  }

  let statsData = $state<StatsResponse | null>(null);
  let minerData = $state<MinersResponse | null>(null);
  let statsReachable = $state<boolean | null>(null);
  let minersReachable = $state<boolean | null>(null);
  let lastChecked = $state(0);
  let refreshing = $state(false);

  const connectionState = $derived(
    statsReachable === null && minersReachable === null ? 'CHECKING'
    : statsReachable && minersReachable ? 'LIVE'
    : statsReachable || minersReachable ? 'PARTIAL'
    : 'UNAVAILABLE'
  );

  const onlineMinerCount = $derived(
    minerData
      ? Object.values(minerData.miners ?? {}).filter(miner => !miner.offline).length
      : 0
  );

  const poolHashrate = $derived(
    Number(statsData?.hashrate ?? minerData?.hashrate ?? 0)
  );

  async function refreshPoolStatus() {
    if (refreshing) return;
    refreshing = true;

    const results = await Promise.allSettled([getStats(), getMiners()]);

    if (results[0].status === 'fulfilled') {
      statsData = results[0].value;
      statsReachable = true;
    } else {
      statsReachable = false;
    }

    if (results[1].status === 'fulfilled') {
      minerData = results[1].value;
      minersReachable = true;
    } else {
      minersReachable = false;
    }

    lastChecked = Date.now();
    refreshing = false;
  }

  onMount(() => {
    const savedWallet = localStorage.getItem('login') ?? '';
    if (/^0x[a-fA-F0-9]{40}$/.test(savedWallet.trim())) {
      wallet = savedWallet.trim();
    }

    void refreshPoolStatus();
    const poolTimer = setInterval(() => void refreshPoolStatus(), 15000);

    if (walletValid) void verifyFirstShare();

    const shareTimer = setInterval(() => {
      if (walletValid && shareState !== 'checking') {
        void verifyFirstShare();
      }
    }, 15000);

    return () => {
      clearInterval(poolTimer);
      clearInterval(shareTimer);
    };
  });

</script>

<section class="midnight-onboarding">
  <div class="midnight-onboarding-eyebrow">MIDNIGHT 2030 / MINER ONBOARDING</div>

  <div class="page-header">
    <h1>Start mining ETC.</h1>
  </div>

  <p>
    Connect your Etchash miner to MIDNIGHT POOL. Choose your mining software,
    enter your Ethereum Classic wallet address, and generate your setup below.
  </p>

  <div class="midnight-setup-panel">
    <div class="midnight-setup-heading">
      <span class="midnight-setup-step">01 / YOUR IDENTITY</span>
      <h2>Where should your rewards go?</h2>
      <p>Enter your ETC wallet address. This is your miner login.</p>
    </div>

    <label class="midnight-setup-label" for="etc-wallet">ETC WALLET ADDRESS</label>
    <input
      id="etc-wallet"
      class="midnight-wallet-input"
      type="text"
      bind:value={wallet}
      oninput={() => {
        shareState = 'idle';
        firstShareAt = null;
      }}
      placeholder="0xYourEthereumClassicWalletAddress"
      autocomplete="off"
      autocapitalize="off"
      spellcheck="false"
      aria-describedby="etc-wallet-feedback"
      aria-invalid={wallet.trim().length > 0 && !walletValid}
    />
    <p id="etc-wallet-feedback" class="midnight-wallet-feedback" aria-live="polite">
      {#if !wallet.trim()}
        Enter your 42-character ETC wallet address.
      {:else if walletValid}
        <span class="valid">FORMAT VALID — 0x address with 40 hexadecimal characters.</span>
      {:else}
        <span class="invalid">INVALID FORMAT — check the 0x prefix and 40 hexadecimal characters.</span>
      {/if}
    </p>

    <div class="midnight-setup-heading midnight-miner-choice">
      <span class="midnight-setup-step">02 / MINING SOFTWARE</span>
      <h2>Choose your miner.</h2>
      <p>Already mining? Check your wallet activity below without selecting or downloading software. New miners can choose a compatible client to generate their setup.</p>
    </div>

    <div class="midnight-miner-options">
      <button
        type="button"
        class:active={selectedMiner === 'lolminer'}
        aria-pressed={selectedMiner === 'lolminer'}
        onclick={() => {
          selectedMiner = 'lolminer';
          copyMessage = '';
        }}
      >
        <strong>lolMiner</strong>
        <span>GPU · Etchash</span>
      </button>

      <button
        type="button"
        class:active={selectedMiner === 'nanominer'}
        aria-pressed={selectedMiner === 'nanominer'}
        onclick={() => {
          selectedMiner = 'nanominer';
          copyMessage = '';
        }}
      >
        <strong>nanominer</strong>
        <span>GPU · Mainnet only</span>
      </button>
    </div>

{#if selectedMiner}
    <div class="midnight-setup-output">
      <div class="midnight-setup-output-top">
        <div>
          <span class="midnight-setup-step">03 / YOUR CONFIGURATION</span>
          <h2>{selectedMiner === 'lolminer' ? 'lolMiner command' : 'nanominer configuration'}</h2>
        </div>
        <span class="midnight-setup-network">ETC · {$config.network}</span>
      </div>

      <pre>{setupText}</pre>

      <div class="midnight-setup-actions">
        <button
          type="button"
          class="midnight-setup-copy"
          onclick={copySetup}
          disabled={!walletValid || !selectedMiner || (selectedMiner === 'nanominer' && $config.network === 'mordor')}
        >
          COPY {selectedMiner === 'lolminer' ? 'COMMAND' : 'CONFIGURATION'}
        </button>
        <button type="button" class="midnight-setup-copy" onclick={askJett}>
          ASK JETT ABOUT THIS SETUP
        </button>
        <span class="midnight-copy-feedback" aria-live="polite">{copyMessage}</span>
      </div>
    </div>
{/if}
  </div>


  <section class="midnight-live-readiness" aria-live="polite">
    <div class="midnight-readiness-top">
      <div>
        <span class="midnight-setup-step">POOL TELEMETRY / LIVE CHECK</span>
        <h2>Connection readiness</h2>
      </div>
      <span class="midnight-readiness-state" class:live={connectionState === 'LIVE'} class:partial={connectionState === 'PARTIAL'} class:offline={connectionState === 'UNAVAILABLE'}>
        <i></i>{connectionState}
      </span>
    </div>

    <p class="midnight-readiness-note">
      Pool API visibility only. This does not confirm that your own miner is connected.
    </p>

    <div class="midnight-readiness-metrics">
      <div>
        <span>STATS API</span>
        <strong>{statsReachable === null ? 'CHECKING' : statsReachable ? 'REACHABLE' : 'UNAVAILABLE'}</strong>
      </div>
      <div>
        <span>MINERS API</span>
        <strong>{minersReachable === null ? 'CHECKING' : minersReachable ? 'REACHABLE' : 'UNAVAILABLE'}</strong>
      </div>
      <div>
        <span>KNOWN ONLINE MINERS</span>
        <strong>{minersReachable ? onlineMinerCount : '—'}</strong>
      </div>
      <div>
        <span>POOL HASHRATE</span>
        <strong>{statsReachable || minersReachable ? poolHashrate.toLocaleString(undefined, { maximumFractionDigits: 2 }) + ' H/s' : '—'}</strong>
      </div>
    </div>

    <div class="midnight-readiness-footer">
      <span>{lastChecked ? 'Last checked ' + new Date(lastChecked).toLocaleTimeString() : 'Waiting for first check'}</span>
      <button type="button" onclick={refreshPoolStatus} disabled={refreshing}>
        {refreshing ? 'CHECKING…' : 'REFRESH STATUS'}
      </button>
    </div>
  </section>


  <section class="midnight-setup-panel midnight-first-share" aria-labelledby="first-share-title">
    <div class="midnight-setup-heading">
      <span class="midnight-setup-step">04 / CONNECTION VERIFICATION</span>
      <h2 id="first-share-title">Check accepted-share activity.</h2>
      <p>Check the pool account record for previously accepted shares from this ETC wallet. This does not confirm a current miner connection.</p>
    </div>

    <button
      class="midnight-copy-button"
      type="button"
      onclick={verifyFirstShare}
      disabled={!walletValid || shareState === 'checking'}
    >
      {shareState === 'checking' ? 'CHECKING ACCOUNT…' : 'CHECK ACCOUNT ACTIVITY'}
    </button>

    <p class="midnight-wallet-feedback" aria-live="polite">
      {#if !walletValid}
        Enter a valid ETC wallet address above to begin verification.
      {:else if shareState === 'idle'}
        Verification has not been run yet.
      {:else if shareState === 'checking'}
        Checking the live pool account record…
      {:else if shareState === 'pending'}
        No accepted share is recorded for this wallet yet. Connect your miner and submit work, then check again.
      {:else if shareState === 'verified'}
        <span class="valid">ACCEPTED-SHARE ACTIVITY RECORDED — {firstShareDate}</span>
        <a href={'#/account/' + encodeURIComponent(wallet.trim().toLowerCase())}>OPEN YOUR MINING ACCOUNT →</a>
      {:else if shareState === 'error'}
        Account lookup failed. Check your connection and try again.
      {/if}
    </p>
  </section>

{#if selectedMiner}
  <div class="midnight-downloads">
    <h2>Get your mining software.</h2>
    {#if selectedMiner === 'lolminer'}
      <p>
        Download
        <a href="https://github.com/Lolliedieb/lolMiner-releases/releases" target="_blank" rel="noreferrer">lolMiner</a>
        (version 1.12 or newer), extract it, and run the generated command from its folder.
      </p>
    {:else}
      {#if $config.network === 'mordor'}
        <p class="callout callout-danger">nanominer setup is for ETC Mainnet only. Select lolMiner for this network.</p>
      {:else}
        <p>
          Download
          <a href="https://github.com/nanopool/nanominer/releases" target="_blank" rel="noreferrer">nanominer</a>
          (version 1.12.0 or newer), then save the generated configuration as its ETC config.
        </p>
      {/if}
    {/if}
  </div>
{/if}

  <div class="callout callout-info">
    <p><strong>PLATFORM COMPATIBILITY</strong></p>
    <ul>
      <li><strong>Windows and Linux GPU:</strong> Official lolMiner and nanominer releases are available. Use ETC Etchash and the MIDNIGHT eth-proxy protocol.</li>
      <li><strong>Android ARM CPU:</strong> The MIDNIGHT CPU miner has connected and submitted accepted shares. A public prebuilt download is not published yet; do not use unverified binaries.</li>
      <li><strong>macOS and other architectures:</strong> MIDNIGHT has not yet validated public miner builds for these platforms. Compatible Etchash software using eth-proxy may work, but connection and accepted shares must be verified.</li>
    </ul>
    Official downloads:
    <a href="https://github.com/Lolliedieb/lolMiner-releases/releases" target="_blank" rel="noreferrer">lolMiner</a>
    ·
    <a href="https://github.com/nanopool/nanominer/releases" target="_blank" rel="noreferrer">nanominer</a>
  </div>

  <div class="midnight-pool-destination">
    <span class="midnight-setup-step">POOL CONNECTION</span>
    <strong>{endpoint}</strong>
    <span>Ethereum Classic · Etchash</span>
  </div>

  <div class="callout callout-info">
    <p>
      MIDNIGHT is built for broad, independent miner participation. GPU and CPU
      miners can connect when their mining software supports ETC Etchash and this
      pool's eth-proxy Stratum protocol. Verified GPU clients include lolMiner
      and nanominer; our Android ARM CPU miner has also connected and submitted
      accepted shares. Compatibility depends on the miner software, operating
      system, hardware architecture and configuration. NiceHash's separate
      Stratum protocol is not currently supported. MIDNIGHT is independently
      operated and committed to transparent pool statistics and accountable
      reward records. Mining outcomes and network conditions are not guaranteed.
    </p>
  </div>
</section>

<style>
  .midnight-setup-panel {
    margin: 28px 0;
    padding: clamp(18px, 4vw, 32px);
    border: 1px solid rgba(139,220,240,.22);
    border-radius: 18px;
    background: linear-gradient(145deg, #10263a, #091827 65%, #071321);
    box-shadow: 0 20px 55px rgba(0,0,0,.18);
  }

  .midnight-setup-heading { margin-bottom: 20px; }
  .midnight-setup-heading h2,
  .midnight-setup-output h2,
  .midnight-downloads h2 {
    margin: 7px 0;
    color: #e4f1f8;
    font-size: clamp(17px, 3vw, 22px);
  }
  .midnight-setup-heading p,
  .midnight-downloads p { color: #a9bdcc; }

  .midnight-setup-step {
    color: #8bdcf0;
    font-size: 9px;
    font-weight: 800;
    letter-spacing: .17em;
  }

  .midnight-setup-label {
    display: block;
    margin-bottom: 8px;
    color: #c5d7e2;
    font-size: 10px;
    font-weight: 800;
    letter-spacing: .1em;
  }

  .midnight-wallet-input {
    box-sizing: border-box;
    width: 100%;
    min-height: 48px;
    padding: 12px 14px;
    border: 1px solid rgba(139,220,240,.3);
    border-radius: 9px;
    outline: none;
    background: rgba(3,13,24,.65);
    color: #e4f1f8;
    font: 13px ui-monospace, monospace;
  }
  .midnight-wallet-input:focus { border-color: #8bdcf0; }
  .midnight-wallet-feedback {
    min-height: 17px;
    margin: 8px 0 0;
    color: #a9bdcc;
    font-size: 11px;
  }
  .midnight-wallet-feedback .valid { color: #83dcb6; }
  .midnight-wallet-feedback .invalid { color: #ff9a9a; }

  .midnight-miner-choice { margin: 30px 0 14px; }

  .midnight-miner-options {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
  }
  .midnight-miner-options button {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 6px;
    padding: 16px;
    border: 1px solid rgba(139,220,240,.2);
    border-radius: 11px;
    background: rgba(3,13,24,.45);
    color: #e4f1f8;
    text-align: left;
    cursor: pointer;
  }
  .midnight-miner-options button.active {
    border-color: #8bdcf0;
    background: rgba(75,158,194,.17);
    box-shadow: inset 0 0 0 1px rgba(139,220,240,.16);
  }
  .midnight-miner-options button strong { font-size: 14px; }
  .midnight-miner-options button span { color: #a9bdcc; font-size: 10px; }

  .midnight-setup-output {
    margin-top: 24px;
    padding: 18px;
    border: 1px solid rgba(139,220,240,.18);
    border-radius: 12px;
    background: rgba(2,10,19,.65);
  }
  .midnight-setup-output-top {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    flex-wrap: wrap;
    gap: 10px;
  }
  .midnight-setup-network {
    color: #8bdcf0;
    font-size: 9px;
    text-transform: uppercase;
  }
  .midnight-setup-output pre {
    overflow-x: auto;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    margin: 16px 0;
    padding: 14px;
    border-radius: 8px;
    background: #030b13;
    color: #cce8f3;
    font: 12px/1.7 ui-monospace, monospace;
  }
  .midnight-setup-actions {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 12px;
  }
  .midnight-setup-copy {
    padding: 11px 16px;
    border: 1px solid rgba(139,220,240,.45);
    border-radius: 8px;
    background: rgba(75,158,194,.18);
    color: #e4f1f8;
    font-size: 10px;
    font-weight: 800;
    letter-spacing: .08em;
    cursor: pointer;
  }
  .midnight-setup-copy:hover:not(:disabled) { background: rgba(75,158,194,.3); }
  .midnight-setup-copy:disabled {
    opacity: .4;
    cursor: not-allowed;
  }
  .midnight-copy-feedback { color: #83dcb6; font-size: 11px; }

  .midnight-downloads { margin: 28px 0; }
  .midnight-pool-destination {
    display: flex;
    flex-direction: column;
    gap: 7px;
    margin: 24px 0;
    padding: 18px;
    border-left: 3px solid #8bdcf0;
    background: rgba(75,158,194,.08);
  }
  .midnight-pool-destination strong {
    color: #e4f1f8;
    font: 14px ui-monospace, monospace;
    overflow-wrap: anywhere;
  }
  .midnight-pool-destination > span:last-child {
    color: #a9bdcc;
    font-size: 11px;
  }

  @media(max-width:520px) {
    .midnight-miner-options { grid-template-columns: 1fr; }
    .midnight-setup-output { padding: 13px; }
  }

  .midnight-live-readiness {
    margin: 28px 0;
    padding: clamp(17px, 4vw, 25px);
    border: 1px solid rgba(139,220,240,.23);
    border-radius: 15px;
    background: linear-gradient(145deg, rgba(16,38,58,.92), rgba(7,19,33,.96));
  }
  .midnight-readiness-top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 12px;
  }
  .midnight-readiness-top h2 {
    margin: 7px 0;
    color: #e4f1f8;
    font-size: 19px;
  }
  .midnight-readiness-state {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    padding: 7px 10px;
    border: 1px solid rgba(169,189,204,.25);
    border-radius: 20px;
    color: #c4d3de;
    font-size: 10px;
    font-weight: 800;
    letter-spacing: .1em;
  }
  .midnight-readiness-state i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: #9aaab5;
  }
  .midnight-readiness-state.live i { background: #83dcb6; }
  .midnight-readiness-state.partial i { background: #f0c878; }
  .midnight-readiness-state.offline i { background: #ed8585; }
  .midnight-readiness-note {
    margin: 8px 0 18px;
    color: #a9bdcc;
    font-size: 11px;
  }
  .midnight-readiness-metrics {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
  }
  .midnight-readiness-metrics > div {
    display: flex;
    flex-direction: column;
    gap: 7px;
    min-width: 0;
    padding: 13px;
    border: 1px solid rgba(139,220,240,.13);
    border-radius: 9px;
    background: rgba(3,13,24,.4);
  }
  .midnight-readiness-metrics span {
    color: #8fa9bb;
    font-size: 9px;
    letter-spacing: .09em;
  }
  .midnight-readiness-metrics strong {
    color: #dceaf3;
    font-size: 13px;
    overflow-wrap: anywhere;
  }
  .midnight-readiness-footer {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 12px;
    margin-top: 16px;
    color: #91a8b8;
    font-size: 10px;
  }
  .midnight-readiness-footer button {
    padding: 9px 12px;
    border: 1px solid rgba(139,220,240,.3);
    border-radius: 7px;
    background: rgba(75,158,194,.12);
    color: #dceaf3;
    font-size: 9px;
    font-weight: 800;
    cursor: pointer;
  }
  .midnight-readiness-footer button:disabled {
    opacity: .5;
    cursor: wait;
  }
  @media(max-width:420px) {
    .midnight-readiness-metrics { grid-template-columns: 1fr; }
  }

</style>
