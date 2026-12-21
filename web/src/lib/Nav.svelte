<script lang="ts">
  import Icon from './Icon.svelte';
  import Logo from './Logo.svelte';
  import { statsPoller } from './stores';
  import { theme, toggleTheme } from './theme';

  let { path }: { path: string } = $props();

  const items = [
    { href: '#/', label: 'Home', section: 'NETWORK', icon: 'home', match: (p: string) => p === '/' },
    { href: '#/blocks', label: 'Blocks', section: 'NETWORK', icon: 'blocks', match: (p: string) => p.startsWith('/blocks') },
    { href: '#/miners', label: 'Miners', section: 'MINING', groupStart: true, icon: 'users', match: (p: string) => p.startsWith('/miners') },
    { href: '#/payments', label: 'Payments', section: 'MINING', icon: 'send', match: (p: string) => p.startsWith('/payments') },
    { href: '#/ai', label: 'JETT', section: 'INTELLIGENCE', groupStart: true, icon: 'gauge', match: (p: string) => p.startsWith('/ai') },
    { href: '#/help', label: 'Support', section: 'SUPPORT', groupStart: true, icon: 'rocket', match: (p: string) => p.startsWith('/help') },
    { href: '#/about', label: 'About', section: 'COMPANY', groupStart: true, icon: 'about', match: (p: string) => p.startsWith('/about') },
  ];

  // Immature badge = immature + candidate blocks, from the shared pool stats.
  const immature = $derived(
    ($statsPoller.data?.immatureTotal ?? 0) + ($statsPoller.data?.candidatesTotal ?? 0),
  );
</script>

<nav class="navbar midnight-nav">
  <div class="container navbar-inner">
    <a class="navbar-brand" href="#/">
      <Logo size={28} />
      <span class="midnight-nav-brand">
        <strong class="midnight-nav-wordmark">MIDNIGHT</strong>
        <small>INDEPENDENT MINING INFRASTRUCTURE</small>
      </span>
    </a>
    <div class="nav-links">
      {#each items as item (item.href)}
        {#if item.groupStart}
          <span class="midnight-nav-divider" aria-hidden="true"></span>
        {/if}
        <a
          href={item.href}
          class:active={item.match(path)}
          aria-current={item.match(path) ? 'page' : undefined}
          title={item.section}
        >
          <Icon name={item.icon} />
          <span class="nav-label">{item.label}</span>
          {#if item.label === 'Blocks' && immature > 0}
            <span class="badge success">{immature}</span>
          {/if}
        </a>
      {/each}
      <button
        class="theme-toggle"
        type="button"
        onclick={toggleTheme}
        aria-label="Toggle dark mode"
        title="Toggle dark mode">
        <Icon name={$theme === 'dark' ? 'sun' : 'moon'} />
      </button>
    </div>
  </div>
</nav>
