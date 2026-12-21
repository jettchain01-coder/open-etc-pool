<script lang="ts">
  import { config } from '../lib/config';
  import JettEmblem from '../lib/JettEmblem.svelte';

  const endpoint = $derived(
    `${$config.stratumHost}:${$config.stratumPort}`
  );

  function askJett(prompt: string) {
    window.dispatchEvent(
      new CustomEvent('midnight:jett', { detail: prompt })
    );
  }
</script>

<svelte:head>
  <title>JETT Intelligence | MIDNIGHT 2030</title>
  <meta name="description" content="MIDNIGHT 2030 JETT intelligence workspace for ETC mining guidance, pool information and wallet security." />
</svelte:head>

<main class="midnight-jett-workspace">
  <div class="jett-workspace-topline">
    <div class="jett-breadcrumb">MIDNIGHT <span>/</span> INTELLIGENCE <span>/</span> JETT</div>
    <div class="jett-access-state"><i></i> READ-ONLY ACCESS</div>
  </div>

  <section class="jett-workspace-hero">
    <div class="jett-hero-copy">
      <div class="jett-eyebrow">INTELLIGENCE OFFICER <span>·</span> 001</div>
      <h1>Understand.<br /><span>Verify.</span> Protect.</h1>
      <p class="jett-hero-lead">
        Meet JETT. The intelligence interface for your MIDNIGHT mining
        operation — designed to make complex pool information clearer,
        safer and easier to act on.
      </p>
      <button class="jett-primary-action" type="button"
        onclick={() => askJett('Show live pool status, hashrate, miners and block information.')}>
        <span>OPEN INTELLIGENCE SESSION</span>
        <span aria-hidden="true">↗</span>
      </button>
      <div class="jett-hero-footnote">GUIDED ASSISTANCE <span>·</span> VERIFIED POOL DATA <span>·</span> HUMAN-CONTROLLED ACTIONS</div>
    </div>

    <div class="jett-emblem-stage">
      <div class="jett-stage-orbit jett-orbit-one"></div>
      <div class="jett-stage-orbit jett-orbit-two"></div>
      <div class="jett-stage-crosshair jett-crosshair-one"></div>
      <div class="jett-stage-crosshair jett-crosshair-two"></div>
      <div class="jett-stage-emblem">
        <JettEmblem size={148} state="idle" />
      </div>
      <div class="jett-stage-index">J / 001</div>
      <div class="jett-stage-caption">
        <span>JETT CORE IDENTITY</span>
        <strong>INTELLIGENCE PRESENCE</strong>
      </div>
    </div>
  </section>

  <section class="jett-doctrine">
    <div class="jett-section-index">01 <span>/ OPERATING DOCTRINE</span></div>
    <div class="jett-doctrine-content">
      <p class="jett-doctrine-statement">
        Understand the situation. Verify the facts.<br />
        Protect the operation. Recommend the next best action.
      </p>
      <p class="jett-doctrine-description">
        JETT is designed to be analytical, proactive, protective and
        transparent. Recommendations should be grounded in available
        information — never invented certainty.
      </p>
    </div>
  </section>

  <section class="jett-capabilities">
    <div class="jett-section-heading">
      <div>
        <div class="jett-section-index">02 <span>/ OPERATIONAL CAPABILITIES</span></div>
        <h2>What do you need to know?</h2>
      </div>
      <p>Choose an area to begin a guided session with JETT.</p>
    </div>

    <div class="jett-capability-grid">
      <button class="jett-capability-card" type="button"
        onclick={() => askJett('How do I start mining ETC on my device?')}>
        <span class="jett-card-number">01</span>
        <span class="jett-card-type">ONBOARDING</span>
        <h3>Start mining.</h3>
        <p>Understand your pool connection, wallet username and compatible miner setup.</p>
        <span class="jett-card-link">PLAN YOUR SETUP <b>↗</b></span>
      </button>

      <button class="jett-capability-card" type="button"
        onclick={() => askJett('Why are my shares rejected? Help me troubleshoot my miner connection.')}>
        <span class="jett-card-number">02</span>
        <span class="jett-card-type">DIAGNOSTICS</span>
        <h3>Find the fault.</h3>
        <p>Work through connection problems, rejected shares and hashrate changes.</p>
        <span class="jett-card-link">INVESTIGATE <b>↗</b></span>
      </button>

      <button class="jett-capability-card" type="button"
        onclick={() => askJett('Show live pool status, hashrate, miners and block information.')}>
        <span class="jett-card-number">03</span>
        <span class="jett-card-type">POOL INTELLIGENCE</span>
        <h3>Read the network.</h3>
        <p>Request available pool statistics, miner counts and block information.</p>
        <span class="jett-card-link">REQUEST LIVE DATA <b>↗</b></span>
      </button>

      <button class="jett-capability-card" type="button"
        onclick={() => askJett('How do I protect my ETC wallet and account?')}>
        <span class="jett-card-number">04</span>
        <span class="jett-card-type">SECURITY</span>
        <h3>Protect your assets.</h3>
        <p>Learn safe wallet lookup practices and protect sensitive credentials.</p>
        <span class="jett-card-link">REVIEW SECURITY <b>↗</b></span>
      </button>
    </div>
  </section>

  <section class="jett-connection-panel">
    <div class="jett-connection-copy">
      <div class="jett-section-index">03 <span>/ POOL CONNECTION</span></div>
      <h2>Connected to the<br />MIDNIGHT operation.</h2>
      <p>
        The public mining endpoint configured for this website.
        Use your own compatible mining software and hardware to connect.
      </p>
    </div>
    <div class="jett-endpoint-readout">
      <span>CONFIGURED STRATUM ENDPOINT</span>
      <code>{endpoint}</code>
      <div class="jett-endpoint-divider"></div>
      <span>NETWORK</span>
      <strong>{$config.network}</strong>
    </div>
  </section>

  <section class="jett-integrity">
    <div class="jett-integrity-symbol"><JettEmblem size={32} state="verified" /></div>
    <div>
      <div class="jett-section-index">04 <span>/ TRUST & TRANSPARENCY</span></div>
      <h2>Intelligence without illusion.</h2>
      <p>
        JETT currently uses deterministic guidance and read-only pool API
        requests. It does not execute commands, control payouts or access
        private credentials. It is not yet connected to a generative AI model.
        Never share private keys, seed phrases or passwords.
      </p>
    </div>
  </section>

  <footer class="jett-workspace-footer">
    <span>MIDNIGHT 2030 <i>·</i> BUILT FOR THE LONG HORIZON</span>
    <a href="#/help">MINER KNOWLEDGE & SETUP <b>↗</b></a>
  </footer>
</main>
