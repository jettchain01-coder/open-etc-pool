<script lang="ts">
  import { onMount } from 'svelte';
  import { config } from './config';
  import { getStats, getMiners, getBlocks, getAccount, NotFoundError } from './api';
  import JettEmblem from './JettEmblem.svelte';
import {
  formatBalance,
  formatHashrate,
  formatNumber,
  formatDate,
  formatRelative
} from './format';

  type Message = {
    role: 'assistant' | 'user';
    text: string;
  };

  let open = $state(false);
  let input = $state('');
  let busy = $state(false);
  let device = $state('Detecting device…');
  let messages = $state<Message[]>([
    {
      role: 'assistant',
      text: 'Welcome to JETT, your MIDNIGHT 2030 Intelligence Officer. I can guide you through mining setup, pool operations, account information and troubleshooting. What would you like to do?'
    }
  ]);

  const endpoint = $derived(
    `${$config.stratumHost}:${$config.stratumPort}`
  );

  onMount(() => {
    const onJettRequest = (event: Event) => {
      const prompt = (event as CustomEvent<string>).detail;
      if (typeof prompt === 'string' && prompt.trim()) {
        open = true;
        void respond(prompt);
      }
    };
    window.addEventListener('midnight:jett', onJettRequest);

    const ua = navigator.userAgent.toLowerCase();

    if (/android/.test(ua)) device = 'Android device';
    else if (/iphone|ipad/.test(ua)) device = 'Apple mobile device';
    else if (/windows/.test(ua)) device = 'Windows computer';
    else if (/linux/.test(ua)) device = 'Linux computer';
    else if (/macintosh|mac os/.test(ua)) device = 'Mac computer';
    else device = 'Computer or other device';

    try {
      if (!localStorage.getItem('midnight-ai-welcomed')) {
        messages = [
          ...messages,
          {
            role: 'assistant',
            text: `I see you're visiting from an ${device}. I can guide you through MIDNIGHT pool setup for your device.`
          }
        ];
        localStorage.setItem('midnight-ai-welcomed', '1');
        open = true;
      }
    } catch {
      // Assistant remains usable when browser storage is unavailable.
    }

    return () => window.removeEventListener('midnight:jett', onJettRequest);
  });

  function formatRate(value: number): string {
    if (!Number.isFinite(value) || value <= 0) return '0 H/s';
    if (value >= 1e12) return (value / 1e12).toFixed(2) + ' TH/s';
    if (value >= 1e9) return (value / 1e9).toFixed(2) + ' GH/s';
    if (value >= 1e6) return (value / 1e6).toFixed(2) + ' MH/s';
    if (value >= 1e3) return (value / 1e3).toFixed(2) + ' KH/s';
    return value.toFixed(2) + ' H/s';
  }

  function answerFor(text: string): string {
    const q = text.toLowerCase();

    if (/reject|invalid share|stale share/.test(q)) {
      return 'Rejected shares can result from stale jobs, incorrect miner settings, unstable network connections, or a miner using an incompatible protocol. Check that your miner is configured for Ethereum Classic (ETC), Etchash, and the exact pool endpoint shown here. Compare the rejection message in your miner log. Do not share private keys or passwords.';
    }

    if (/connect|connection|offline|disconnect|cannot connect/.test(q)) {
      return `Your configured Stratum endpoint is ${endpoint}. Check that the miner can reach this host and port, that the selected mining software supports ETC Etchash, and that your wallet address is entered as the username. If using a relay, check that its TCP forwarding is online.`;
    }

    if (/low hashrate|slow|performance|hashrate/.test(q)) {
      return 'Hashrate depends on your hardware, miner implementation, temperature, power limits, and mining software. Check the miner’s local reported hashrate first, then compare it with the pool’s longer measurement window. A short pool window can fluctuate. CPU mining is generally not recommended for competitive Etchash mining.';
    }

    if (/payout|payment|paid|balance/.test(q)) {
      return 'You can inspect recorded pool payments on the Payments page and your wallet-specific balance and payout history through Account. Use your public ETC wallet address for account lookup. Never enter a seed phrase, private key, or exchange password into this website.';
    }

    if (/wallet|account|worker/.test(q)) {
      return 'MIDNIGHT identifies mining accounts using the public ETC wallet address configured as the miner username. Open the Account page and enter that public address to inspect available worker, balance, and payment information.';
    }

    if (/setup|start|begin|mine|miner|lolminer|nanominer/.test(q)) {
      return `To get started, configure an ETC-compatible Etchash miner with this Stratum endpoint: ${endpoint}. Use your public ETC wallet address as the username. The How To Mine page contains example configurations. Your detected device is: ${device}.`;
    }

    if (/block|candidate|accepted|network/.test(q)) {
      return 'I can retrieve the pool’s published block and network snapshot when you ask for live status. A candidate, an accepted Mainnet block, and a matured block are different states; I will not describe a candidate as a confirmed reward.';
    }

    if (/help|what can you do|hello|hi\b/.test(q)) {
      return 'I can help with miner setup, connection problems, rejected shares, hashrate explanations, public wallet account lookup, payments, and pool status. Try asking: “How do I connect my Android miner?” or “Show live pool status.”';
    }

    return 'I can help with ETC Etchash setup, Stratum connections, rejected shares, hashrate, account lookup, payments, and live pool status. Try describing the issue you are seeing, including the miner error message if available. Do not include passwords, seed phrases, or private keys.';
  }

  async function respond(prompt: string) {
  const q = prompt.trim();
  if (!q || busy) return;

  messages = [...messages, { role: 'user', text: q }];
  input = '';
  busy = true;

  try {
    const walletMatch = q.match(/0x[a-fA-F0-9]{40}/);

    if (walletMatch) {
      const wallet = walletMatch[0].toLowerCase();

      try {
        const account = await getAccount(wallet);
        const s = account.stats ?? {};

        const money = (key: string): string => {
          const value = s[key];
          return value === undefined || value === null || value === ''
            ? 'Unavailable'
            : `${formatBalance(value)} ETC`;
        };

        const rate = (value: number | null | undefined): string =>
          value === undefined || value === null || !Number.isFinite(value)
            ? 'Unavailable'
            : formatHashrate(value);

        const lastShareValue = Number(s.lastShare);
        const lastShare = Number.isFinite(lastShareValue) && lastShareValue > 0
          ? formatRelative(lastShareValue * 1000)
          : 'No recorded share timestamp';

        const workerEntries = Object.entries(account.workers ?? {});
        const workerLines = workerEntries
          .sort((a, b) => (Number(b[1].hr2) || 0) - (Number(a[1].hr2) || 0))
          .slice(0, 5)
          .map(([name, worker]) =>
            `${name}: ${worker.offline ? 'OFFLINE' : 'ONLINE'} · 30m ${rate(worker.hr)} · 3h ${rate(worker.hr2)}`
          );

        const recentPayments = [...(account.payments ?? [])]
          .sort((a, b) => Number(b.timestamp) - Number(a.timestamp))
          .slice(0, 3)
          .map(payment => {
            const tx = payment.tx
              ? `${payment.tx.slice(0, 12)}…${payment.tx.slice(-8)}`
              : 'Transaction hash unavailable';
            return `${formatDate(payment.timestamp)} · ${formatBalance(payment.amount)} ETC · ${tx}`;
          });

        const report =
          `JETT · MINER ACCOUNT INTELLIGENCE\n\n` +
          `Wallet: ${wallet.slice(0, 8)}…${wallet.slice(-6)}\n` +
          `Network: ${$config.network}\n` +
          `Account lookup: SUCCESS · API RESPONSE RECEIVED\n\n` +
          `MINING STATUS\n` +
          `Workers online: ${formatNumber(account.workersOnline, 'Unavailable')}\n` +
          `Workers offline: ${formatNumber(account.workersOffline, 'Unavailable')}\n` +
          `Total workers: ${formatNumber(account.workersTotal, 'Unavailable')}\n` +
          `Hashrate (30m): ${rate(account.currentHashrate)}\n` +
          `Hashrate (3h): ${rate(account.hashrate)}\n` +
          `Last recorded share: ${lastShare}\n\n` +
          `ACCOUNT BALANCES\n` +
          `Immature: ${money('immature')}\n` +
          `Balance: ${money('balance')}\n` +
          `Pending: ${money('pending')}\n` +
          `Total paid: ${money('paid')}\n` +
          `Blocks found: ${formatNumber(s.blocksFound, 'Unavailable')}\n\n` +
          `WORKER DETAILS\n` +
          (workerLines.length ? workerLines.join('\n') : 'No worker records returned.') +
          `\n\nPAYMENT RECORDS\n` +
          `Recorded payments: ${formatNumber(account.paymentsTotal, 'Unavailable')}\n` +
          (recentPayments.length ? recentPayments.join('\n') : 'No payment records returned.') +
          `\n\nEVIDENCE & LIMITATIONS\n` +
          `Values are from the pool account API, not direct device telemetry.\n` +
          `Hashrate uses the pool's 30-minute and 3-hour share windows.\n` +
          `Account data may be cached for the configured statistics interval.\n` +
          `A payment record is not independent confirmation of blockchain settlement.`;

        messages = [...messages, { role: 'assistant', text: report }];
      } catch (error) {
        if (error instanceof NotFoundError) {
          messages = [...messages, {
            role: 'assistant',
            text:
              `JETT · ACCOUNT INVESTIGATION\n\n` +
              `Wallet: ${wallet.slice(0, 8)}…${wallet.slice(-6)}\n` +
              `Result: NO RECORDED MINER ACCOUNT\n\n` +
              `The account endpoint returned HTTP 404. The pool currently has no miner account record for this address.\n\n` +
              `This does not mean the wallet is invalid, empty, or unable to receive ETC.`
          }];
        } else {
          messages = [...messages, {
            role: 'assistant',
            text:
              `JETT · ACCOUNT INVESTIGATION\n\n` +
              `Wallet: ${wallet.slice(0, 8)}…${wallet.slice(-6)}\n` +
              `Result: ACCOUNT DATA UNAVAILABLE\n\n` +
              `The account API request failed. This is not evidence that the wallet has no miner record. No account figures have been inferred.`
          }];
        }
      }
    } else if (/\b(account|wallet|worker|balance|payment|payout|my mining)\b/i.test(q)) {
      messages = [...messages, {
        role: 'assistant',
        text:
          `To investigate a mining account, send JETT its public ETC wallet address (0x followed by 40 hexadecimal characters).\n\n` +
          `I will use the read-only pool account API. Never provide a private key or seed phrase.`
      }];
    } else {
      const intent = /status|statistics|stats|hashrate|miners online|blocks|candidates|network height|pool activity/i.test(q);

      if (intent) {
        const results = await Promise.allSettled([
          getStats(),
          getMiners(),
          getBlocks()
        ]);

        const statsResult = results[0];
        const minersResult = results[1];
        const blocksResult = results[2];

        const stats = statsResult.status === 'fulfilled' ? statsResult.value : null;
        const miners = minersResult.status === 'fulfilled' ? minersResult.value : null;
        const blocks = blocksResult.status === 'fulfilled' ? blocksResult.value : null;

        const count = (value: number | undefined): string =>
          typeof value === 'number' && Number.isFinite(value) && value >= 0
            ? Math.trunc(value).toLocaleString()
            : 'Unavailable';

        const heightValues = (stats?.nodes || [])
          .map(node => Number(node.height))
          .filter((value: number) => Number.isFinite(value) && value >= 0);

        const height = heightValues.length
          ? Math.max(...heightValues).toLocaleString()
          : 'Unavailable';

        const rateValue = stats?.hashrate ?? miners?.hashrate;
        const poolRate = typeof rateValue === 'number' &&
          Number.isFinite(rateValue) && rateValue >= 0
          ? formatRate(rateValue)
          : 'Unavailable';

        const accounts = miners?.minersTotal ?? stats?.minersTotal;
        const candidates = blocks
          ? count(blocks.candidatesTotal ?? blocks.candidates?.length)
          : 'Unavailable';
        const immature = blocks
          ? count(blocks.immatureTotal ?? blocks.immature?.length)
          : 'Unavailable';
        const matured = blocks
          ? count(blocks.maturedTotal ?? blocks.matured?.length)
          : 'Unavailable';

        const sourceStatus = (status: string): string =>
          status === 'fulfilled' ? 'RESPONSE RECEIVED' : 'UNAVAILABLE';

        const report =
          `JETT · POOL INTELLIGENCE REPORT\n\n` +
          `Network: ${$config.network}\n` +
          `Pool hashrate: ${poolRate}\n` +
          `Reported miner accounts: ${count(accounts)}\n` +
          `Highest reported node height: ${height}\n\n` +
          `Block candidates: ${candidates}\n` +
          `Immature blocks: ${immature}\n` +
          `Matured blocks: ${matured}\n\n` +
          `SOURCE INVESTIGATION\n` +
          `Pool statistics: ${sourceStatus(statsResult.status)}\n` +
          `Miner accounts: ${sourceStatus(minersResult.status)}\n` +
          `Block records: ${sourceStatus(blocksResult.status)}\n\n` +
          `Check performed: ${new Date().toLocaleTimeString()}\n\n` +
          `EVIDENCE NOTES\n` +
          `A received response confirms that an API source responded; it does not independently verify a blockchain reward.\n` +
          `Miner accounts are not a count of individual physical devices.\n` +
          `Unavailable means that this source did not provide usable data. It does not mean zero.\n` +
          `A candidate, an immature block and a matured block represent different states.`;

        messages = [...messages, { role: 'assistant', text: report }];
      } else {
        messages = [...messages, { role: 'assistant', text: answerFor(q) }];
      }
    }
  } catch {
    messages = [...messages, {
      role: 'assistant',
      text: 'JETT could not complete this investigation because an unexpected response-processing error occurred. Please retry. No unverified pool figures are being reported.'
    }];
  } finally {
    busy = false;
  }
}

function submit(event: SubmitEvent) {
    event.preventDefault();
    void respond(input);
  }
</script>

<div class="midnight-ai-launcher">
  {#if open}
    <section class="midnight-ai-panel" aria-label="MIDNIGHT AI assistant">
      <header class="midnight-ai-header">
        <div class="midnight-ai-identity">
          <JettEmblem size={42} state={busy ? 'investigating' : 'idle'} />
          <div>
            <div class="midnight-ai-kicker">JETT · MIDNIGHT 2030 INTELLIGENCE</div>
            <strong>JETT</strong>
            <small>{busy ? 'Investigating · Read-only' : 'Intelligence Officer · Read-only'}</small>
          </div>
        </div>
        <button class="midnight-ai-close" onclick={() => open = false} aria-label="Close assistant">×</button>
      </header>

      <div class="midnight-ai-context">
        <span class="midnight-ai-dot"></span>
        {device} · {$config.network} network
      </div>

      <div class="midnight-ai-messages" aria-live="polite">
        {#each messages as message}
          <div class:midnight-ai-user={message.role === 'user'} class="midnight-ai-message">
            {message.text}
          </div>
        {/each}
        {#if busy}
          <div class="midnight-ai-message">Checking…</div>
        {/if}
      </div>

      <div class="midnight-ai-prompts">
        <button onclick={() => respond('Show live pool status')}>Live status</button>
        <button onclick={() => respond('Help me connect my miner')}>Connect miner</button>
        <button onclick={() => respond('Why are my shares rejected?')}>Rejected shares</button>
      </div>

      <form class="midnight-ai-form" onsubmit={submit}>
        <input
          bind:value={input}
          placeholder="Ask JETT…"
          aria-label="Ask MIDNIGHT AI"
          maxlength="500"
          disabled={busy}
        />
        <button type="submit" disabled={busy || !input.trim()}>Send</button>
      </form>
      <p class="midnight-ai-disclaimer">Never enter private keys, seed phrases, or passwords.</p>
    </section>
  {/if}

  <button
    class="midnight-ai-launch"
    onclick={() => open = !open}
    aria-label={open ? 'Close JETT' : 'Open JETT'}
    aria-expanded={open}
  >
    <JettEmblem size={32} state={busy ? 'investigating' : 'idle'} />
    <span>JETT</span>
  </button>
</div>
