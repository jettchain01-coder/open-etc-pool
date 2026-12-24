import { writable } from 'svelte/store';

// Runtime configuration comes from the running pool API.
// Defaults keep the website usable when the API is temporarily unavailable.
export interface AppConfig {
  apiUrl: string;
  stratumHost: string;
  stratumPort: number;
  httpHost: string;
  httpPort: number;
  network: string;
  poolFee: number;
  payoutThreshold: string;
  blockTime: number;
  explorerUrl: string;
  unlockerEnabled: boolean;
  payoutsEnabled: boolean;
}

export const defaults: AppConfig = {
  apiUrl: '/',
  stratumHost: '193.26.115.30',
  stratumPort: 22212,
  httpHost: 'http://localhost',
  httpPort: 8888,
  network: 'classic',
  poolFee: 0.01,
  payoutThreshold: 'NOT CONFIGURED',
  blockTime: 13.2,
  explorerUrl: 'https://expedition.dev',
  unlockerEnabled: false,
  payoutsEnabled: false,
};

export const config = writable<AppConfig>(defaults);

// Only allow HTTP(S) or same-origin-relative URLs.
export function sanitizeUrl(value: unknown, fallback: string): string {
  if (typeof value !== 'string' || value === '') return fallback;
  const base = typeof window !== 'undefined'
    ? window.location.origin
    : 'http://localhost';
  try {
    const u = new URL(value, base);
    if (u.protocol === 'http:' || u.protocol === 'https:') return value;
  } catch {
    // Invalid URL: retain the safe default.
  }
  return fallback;
}

export async function loadConfig(): Promise<void> {
  const endpoint = `${defaults.apiUrl}api/config`;

  try {
    const res = await fetch(endpoint, { cache: 'no-store' });
    if (!res.ok) return;

    const loaded = await res.json() as Omit<Partial<AppConfig>, 'payoutThreshold'> & {
payoutThreshold?: unknown;
};

    const poolFee =
      typeof loaded.poolFee === 'number' &&
      Number.isFinite(loaded.poolFee) &&
      loaded.poolFee >= 0 &&
      loaded.poolFee <= 1
        ? loaded.poolFee
        : defaults.poolFee;


  const payoutThreshold =
    typeof loaded.payoutThreshold === 'number' &&
    Number.isFinite(loaded.payoutThreshold) &&
    loaded.payoutThreshold > 0
      ? `${Number(loaded.payoutThreshold.toFixed(9))} ETC`
      : defaults.payoutThreshold;
    const stratumHost =
      typeof loaded.stratumHost === "string" &&
      loaded.stratumHost.trim() !== "" &&
      !/[\s/:?#@]/.test(loaded.stratumHost.trim())
        ? loaded.stratumHost.trim()
        : defaults.stratumHost;
    const stratumPort =
      typeof loaded.stratumPort === "number" &&
      Number.isInteger(loaded.stratumPort) &&
      loaded.stratumPort >= 1 &&
      loaded.stratumPort <= 65535
        ? loaded.stratumPort
        : defaults.stratumPort;

    config.set({
      ...defaults,
      ...loaded,
      apiUrl: sanitizeUrl(loaded.apiUrl, defaults.apiUrl),
      explorerUrl: sanitizeUrl(loaded.explorerUrl, defaults.explorerUrl),
      stratumHost,
      stratumPort,
      poolFee,
      payoutThreshold,
      network: typeof loaded.network === 'string'
        ? loaded.network
        : defaults.network,
      unlockerEnabled: typeof loaded.unlockerEnabled === 'boolean'
        ? loaded.unlockerEnabled
        : defaults.unlockerEnabled,
      payoutsEnabled: typeof loaded.payoutsEnabled === 'boolean'
        ? loaded.payoutsEnabled
        : defaults.payoutsEnabled,
    });
  } catch {
    // Keep safe defaults if the API is unavailable or returns invalid JSON.
  }
}
