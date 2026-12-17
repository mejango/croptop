// Only the trusted host resolves ENS. It reads contenthash from the mainnet
// Universal Resolver including wildcard subnames. Do not fall back to DNS.
export async function resolveENSTarget(env, name) {
  if (!env.NODE || typeof name !== 'string' || !/\.eth$/i.test(name) || /[/\\\s]/.test(name)) return null;
  try {
    const response = await fetch(`${env.NODE}/v0/host/ens/${encodeURIComponent(name)}`, {
      redirect: 'manual', signal: AbortSignal.timeout(20000)
    });
    if (!response.ok) return null;
    const target = await response.text();
    return /^\/(ipns\/k[0-9a-z]+|ipfs\/b[a-z2-7]+)$/.test(target) ? target : null;
  } catch {
    return null;
  }
}
