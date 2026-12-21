<script lang="ts">
  import { onMount } from 'svelte';
  import Nav from './lib/Nav.svelte';
  import Footer from './lib/Footer.svelte';
  import { statsPoller, minersPoller, workersPoller } from './lib/stores';
  import Home from './routes/Home.svelte';
  import Account from './routes/Account.svelte';
import WorkerPage from './routes/Worker.svelte';
  import Blocks from './routes/Blocks.svelte';
  import Miners from './routes/Miners.svelte';
  import Payments from './routes/Payments.svelte';
  import Help from './routes/Help.svelte';
  import About from './routes/About.svelte';
  import NotFound from './routes/NotFound.svelte';
  import AIHelp from './routes/AIHelp.svelte';
  import MidnightAI from './lib/MidnightAI.svelte';

  function currentPath(): string {
    return location.hash.replace(/^#/, '') || '/';
  }

  let path = $state(currentPath());

  onMount(() => {
    if (!location.hash) location.hash = '#/';
    const onHash = () => {
      path = currentPath();
      window.scrollTo(0, 0);
    };
    window.addEventListener('hashchange', onHash);
    statsPoller.start();
    minersPoller.start();
    workersPoller.start();
    return () => {
      window.removeEventListener('hashchange', onHash);
      statsPoller.stop();
      minersPoller.stop();
      workersPoller.stop();
    };
  });

  // Minimal hash router. `key` drives remounting: it stays stable across tab
  // switches within blocks/account so those don't refetch, but changes when the
  // account address changes.
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  interface Routed {
    component: any;
    props: Record<string, unknown>;
    key: string;
  }

  const routed = $derived.by((): Routed => {
    const seg = path.split('/').filter(Boolean);
    if (seg.length === 0) return { component: Home, props: {}, key: 'home' };
    switch (seg[0]) {
      case 'account':
        if (seg[1]) {
          const login = seg[1].toLowerCase();

          if (seg[2] === 'worker' && seg[3]) {
            let workerId: string;
            try {
              workerId = decodeURIComponent(seg[3]);
            } catch {
              return { component: NotFound, props: {}, key: 'notfound' };
            }
            return {
              component: WorkerPage,
              props: { login, workerId },
              key: 'account/' + login + '/worker/' + workerId,
            };
          }

          return {
            component: Account,
            props: { login, tab: seg[2] === 'payouts' ? 'payouts' : 'workers' },
            key: 'account/' + login,
          };
        }
        return { component: NotFound, props: {}, key: 'notfound' };
      case 'blocks': {
        const tab = seg[1] === 'immature' ? 'immature' : seg[1] === 'pending' ? 'pending' : 'matured';
        return { component: Blocks, props: { tab }, key: 'blocks' };
      }
      case 'miners':
        return { component: Miners, props: {}, key: 'miners' };
      case 'payments':
        return { component: Payments, props: {}, key: 'payments' };
      case 'help':
        return { component: Help, props: {}, key: 'help' };
      case 'about':
        return { component: About, props: {}, key: 'about' };
      case 'ai':
        return { component: AIHelp, props: {}, key: 'ai' };
      default:
        return { component: NotFound, props: {}, key: 'notfound' };
    }
  });
</script>

<Nav {path} />
<main class="container page">
  {#key routed.key}
    {@const Cmp = routed.component}
    <Cmp {...routed.props} />
  {/key}
</main>
<Footer />
<MidnightAI />
