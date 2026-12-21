import { createPoller } from './poller';
import { getStats, getMiners, getWorkers } from './api';

// Shared pool-stats poll, consumed by the navbar (immature badge) and the home
// page. Started once for the app's lifetime in App.svelte.
export const statsPoller = createPoller(getStats);

// Shared miner telemetry, polled alongside pool statistics.
export const minersPoller = createPoller(getMiners);

// Privacy-safe public worker telemetry.
export const workersPoller = createPoller(getWorkers);
