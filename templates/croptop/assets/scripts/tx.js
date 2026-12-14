// Ensure an injected EIP-1193 wallet exists before attempting wallet calls.
const requireWallet = () => {
  if (typeof window === "undefined" || !window.ethereum) {
    throw new Error("No Ethereum wallet found. Install or unlock a wallet extension.");
  }
  return window.ethereum;
}

// Read-only provider for a known chain; the browser wallet when no chain is given.
const getProvider = (chainId) => {
  const chain = chainById(chainId);
  // staticNetwork skips the chainId probe; batchMaxCount 1 because juicebox.center rejects JSON-RPC batches.
  return chain ? new ethers.JsonRpcProvider(chainRpc(chain), chain.id, { staticNetwork: true, batchMaxCount: 1 }) : new ethers.BrowserProvider(requireWallet());
}

// Juicebox's ERC-2771 trusted forwarder. Same address on every supported chain.
const erc2771ForwarderContract = () => "0x3ba60b60933916a7c87d0860dcee62a0ce34e3e2";

const getSigner = async (chainId) => {
  const provider = getProvider(chainId);
  return await provider.getSigner();
}

const getChainId = async (chainId) => {
  const provider = getProvider(chainId);
  let network = await provider.getNetwork();
  return parseInt(network.chainId);
}

const view = async (chainId, contractAddress, contractAbi, fn, params) => {
    const contract = new ethers.Contract(contractAddress, contractAbi, getProvider(chainId));
    return await contract[fn](...params);
}

const sign = async (contractAddress, contractAbi, fn, params, value) => {
    const contract = new ethers.Contract(contractAddress, contractAbi, await getSigner());
    // Let the wallet estimate gas; a fixed gasLimit made every buy display an inflated max fee.
    const tx = await contract[fn](...params, { value });
    if (!tx) return false;
    return await tx.wait();
}

const isUserRejectedError = (error) => {
  const code = error?.code ?? error?.info?.error?.code;
  if (code === 4001 || code === "ACTION_REJECTED") return true;
  const msg = String(error?.shortMessage || error?.message || error || "");
  return /user rejected|user denied|rejected the request|cancelled|canceled/i.test(msg);
}

const CUSTOM_ERROR_MESSAGES = {
  CTPublisher_PriceTooSmall: "Price is below this shop's minimum.",
  CTPublisher_TotalSupplyTooSmall: "Copies is below this shop's minimum.",
  CTPublisher_TotalSupplyTooBig: "Copies exceeds this shop's maximum.",
  CTPublisher_SplitPercentExceedsMaximum: "Your cut exceeds this shop's maximum.",
  CTPublisher_NotInAllowList: "Your connected wallet is not allowed to add posts to this shop.",
  CTPublisher_UnauthorizedToPostInCategory: "This shop isn't accepting posts in this category.",
  CTPublisher_EmptyEncodedIpfsUri: "This post is missing its NFT metadata CID and cannot be bought yet.",
  CTPublisher_InsufficientEthSent: "Insufficient ETH sent for price and fee.",
  CTPublisher_InvalidFeeBeneficiary: "Invalid fee beneficiary address.",
  CTPublisher_MintNotDelivered: "The collection did not deliver an NFT for this purchase.",
  ERC2771ForwarderExpiredRequest: "The signed request expired. Please request a fresh quote.",
  ERC2771ForwarderInvalidSigner: "Wallet signature did not match the connected account.",
};

// Decode wallet rejections, insufficient funds, and Juicebox v6 custom errors into readable text.
const formatWalletError = (error) => {
  if (isUserRejectedError(error)) return "Transaction cancelled. You can try again.";
  const rawData = error?.data || error?.info?.error?.data || error?.error?.data || "";
  const data = typeof rawData === "string" ? rawData : "";
  // JBTerminalStore_RulesetNotFound: a new shop's first stage starts 6 minutes after deploy.
  if (data.startsWith("0x453ebd8f")) {
    return "This shop isn't open yet. Shops open a few minutes after deploying; try again shortly.";
  }
  if (data.startsWith("0x") && data.length >= 10) {
    const abis = [
      typeof CT_PUBLISHER_ABI !== "undefined" && CT_PUBLISHER_ABI,
      typeof REV_DEPLOYER_ABI !== "undefined" && REV_DEPLOYER_ABI,
      typeof ERC2771_FORWARDER_ABI !== "undefined" && ERC2771_FORWARDER_ABI,
    ].filter(Boolean);
    for (const abi of abis) {
      try {
        const parsed = new ethers.Interface(abi).parseError(data);
        if (parsed?.name) return CUSTOM_ERROR_MESSAGES[parsed.name] || `Contract rejected the transaction (${parsed.name}).`;
      } catch { /* try next ABI */ }
    }
  }
  const msg = String(error?.shortMessage || error?.reason || error?.message || error || "Transaction failed.");
  if (/insufficient funds/i.test(msg)) return "Insufficient funds for gas and payment.";
  return msg;
}

// Switch the connected EIP-1193 wallet to `chainId`, adding the chain if needed.
async function ensureWalletOnChain(chainId) {
  const eth = requireWallet();
  const target = Number(chainId);
  const currentHex = await eth.request({ method: "eth_chainId" });
  if (parseInt(currentHex, 16) === target) return;
  const targetHex = "0x" + target.toString(16);
  try {
    await eth.request({ method: "wallet_switchEthereumChain", params: [{ chainId: targetHex }] });
  } catch (switchError) {
    const code = switchError?.code ?? switchError?.data?.originalError?.code;
    if (code === 4902) {
      await eth.request({ method: "wallet_addEthereumChain", params: [getAddChainParams(target)] });
      await eth.request({ method: "wallet_switchEthereumChain", params: [{ chainId: targetHex }] });
    } else {
      throw switchError;
    }
  }
  const afterHex = await eth.request({ method: "eth_chainId" });
  if (parseInt(afterHex, 16) !== target) {
    throw new Error(`Switch your wallet to ${resolveChainLabel(target) || ("chain " + target)} to continue.`);
  }
}

// Estimate inner call gas for an ERC-2771 forwarded call with a virtual balance override.
const estimateForwardGas = async (chainId, from, to, data, value) => {
  const provider = getProvider(chainId);
  const tx = { from, to, data, value: ethers.toQuantity(value) };
  try {
    const hex = await provider.send("eth_estimateGas", [tx, "latest", { [from]: { balance: "0x56bc75e2d63100000" } }]);
    const padded = BigInt(hex) * 135n / 100n + 100000n;
    return padded > 15000000n ? 15000000n : padded;
  } catch {
    try {
      const est = await provider.estimateGas({ from, to, data, value });
      const padded = est * 135n / 100n + 100000n;
      return padded > 15000000n ? 15000000n : padded;
    } catch {
      // Fallback if RPC cannot estimate (e.g. zero balance on target chain without state override).
      return chainById(chainId)?.testnet ? 12000000n : 8000000n;
    }
  }
}

// Sign an ERC-2771 ForwardRequest for `chainId` and return encoded `execute(...)` calldata.
const signErc2771ForwardRequest = async (forwardRequestData, chainId) => {
  const provider = new ethers.BrowserProvider(requireWallet());
  const signer = await provider.getSigner();
  const address = signer.address;
  if (!address) throw new Error('No signer address');
  // 48 hours from now
  const deadline = Math.floor((Date.now() + 3600 * 48 * 1000) / 1000);
  // Read nonce from the pinned chain RPC so multi-chain switching never reads a stale chain's nonce.
  const forwarderAddress = erc2771ForwarderContract(chainId);
  const forwarder = new ethers.Contract(forwarderAddress, ERC2771_FORWARDER_ABI, getProvider(chainId));
  const nonce = await forwarder.nonces(address);
  // Prepare the typed data for EIP-712 signing
  const domain = {
    name: "Juicebox",
    version: "1",
    chainId: Number(chainId),
    verifyingContract: forwarderAddress,
  };
  const types = {
    ForwardRequest: [
      { name: "from", type: "address" },
      { name: "to", type: "address" },
      { name: "value", type: "uint256" },
      { name: "gas", type: "uint256" },
      { name: "nonce", type: "uint256" },
      { name: "deadline", type: "uint48" },
      { name: "data", type: "bytes" },
    ],
  };
  const message = {
    from: forwardRequestData.from,
    to: forwardRequestData.to,
    value: BigInt(forwardRequestData.value).toString(),
    gas: BigInt(forwardRequestData.gas).toString(),
    nonce: nonce.toString(),
    deadline: deadline.toString(),
    data: forwardRequestData.data,
  };
  // Sign the typed data
  const signature = await signer.signTypedData(domain, types, message);
  // Encode the execute function call
  const iface = new ethers.Interface(ERC2771_FORWARDER_ABI);
  const encoded = iface.encodeFunctionData("execute", [{ ...message, signature }]);
  return encoded;
}

// Params for wallet_addEthereumChain, built from the chain table.
function getAddChainParams(chainId) {
  const chain = chainById(chainId);
  if (!chain) throw new Error('Unknown chainId: ' + chainId);
  return {
    chainId: '0x' + chain.id.toString(16),
    chainName: chain.label,
    nativeCurrency: { name: 'Ether', symbol: 'ETH', decimals: 18 },
    rpcUrls: [chain.rpc],
    blockExplorerUrls: [chain.explorer],
  };
}

// Helper function to handle both single and multi-chain deployments
// `value` is a bigint/number, or an async (chainId) => bigint when it differs per chain.
const handleTransact = async (chainIds, buildDeploymentData, contractAddress, contractABI, functionName, value, useCache = false) => {
  if (!Array.isArray(chainIds)) chainIds = [chainIds];
  const valueOn = async (chainId) => BigInt(typeof value === "function" ? await value(chainId) : (value || 0));
  if (chainIds.length === 1) {
    // Single chain deployment
    const chainId = chainIds[0];
    // Always ensure wallet is on the correct chain before signing
    await ensureWalletOnChain(chainId);
    const contract = contractAddress(chainId);
    if (!contract) return false;
    const deploymentData = await buildDeploymentData(chainId);
    const receipt = await sign(contract, contractABI, functionName, deploymentData, await valueOn(chainId));
    return receipt;
  }
  // Multi-chain deployment with Relayr
  const hasValidCache = useCache && Array.isArray(signedTransactionsCache) && signedTransactionsCache.length > 0 && cacheTimestamp && (Date.now() - cacheTimestamp < CACHE_DURATION);
  let relayrTransactions = [];

  if (hasValidCache) {
    relayrTransactions = signedTransactionsCache;
  } else {
    const userAddress = (await getSigner()).address;
    const iface = new ethers.Interface(contractABI);
    for (const chainId of chainIds) {
      await ensureWalletOnChain(chainId);
      const contract = contractAddress(chainId);
      if (!contract) throw new Error(`Unsupported chain: ${resolveChainLabel(chainId) || chainId}`);
      const deploymentData = await buildDeploymentData(chainId);
      const encodedData = iface.encodeFunctionData(functionName, deploymentData);
      const txValue = await valueOn(chainId);
      const gasLimit = await estimateForwardGas(chainId, userAddress, contract, encodedData, txValue);
      const forwardRequest = {
        from: userAddress,
        to: contract,
        value: txValue.toString(),
        gas: gasLimit.toString(),
        data: encodedData,
      };
      const encoded = await signErc2771ForwardRequest(forwardRequest, chainId);
      relayrTransactions.push({
        chain: chainId,
        data: encoded,
        target: erc2771ForwarderContract(chainId),
        value: txValue.toString(),
      });
    }
  }

  const quote = await getRelayrTxQuote(relayrTransactions, hasValidCache);
  if (!quote) {
    throw new Error("Failed to get Relayr quote");
  }
  return quote;
}

// Cache for signed transactions to avoid re-signing on network retries
let signedTransactionsCache = null;
let cacheTimestamp = null;
const CACHE_DURATION = 5 * 60 * 1000; // 5 minutes

const hasCachedRelayrSignatures = () =>
  Array.isArray(signedTransactionsCache) && signedTransactionsCache.length > 0 && !!cacheTimestamp && (Date.now() - cacheTimestamp < CACHE_DURATION);

const clearRelayrSignatureCache = () => {
  signedTransactionsCache = null;
  cacheTimestamp = null;
}

// Get a quote for a bundle of Relayr transactions
const getRelayrTxQuote = async (relayrTransactions, useCache = false) => {
  if (useCache && hasCachedRelayrSignatures()) {
    relayrTransactions = signedTransactionsCache;
  } else if (!useCache) {
    signedTransactionsCache = relayrTransactions;
    cacheTimestamp = Date.now();
  }
  if (!Array.isArray(relayrTransactions) || relayrTransactions.length === 0) {
    throw new Error("No signed transactions available for Relayr quote.");
  }

  let res;
  try {
    res = await fetch('https://api.relayr.ba5ed.com/v1/bundle/prepaid', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        transactions: relayrTransactions,
        virtual_nonce_mode: "Disabled",
      }),
    });
  } catch (error) {
    console.error('Failed to reach Relayr:', error);
    throw new Error('Network error: Unable to connect to Relayr. Please check your connection and try again.');
  }

  if (!res.ok) {
    let detail = "";
    try {
      const body = await res.text();
      if (body) {
        try { detail = JSON.parse(body).error || JSON.parse(body).message || body; }
        catch { detail = body; }
      }
    } catch { /* ignore */ }
    throw new Error(`Relayr quote failed (HTTP ${res.status})${detail ? ": " + detail.slice(0, 200) : ""}`);
  }

  const result = await res.json();
  clearRelayrSignatureCache();
  return result;
}

// Send a Relayr payment transaction
const sendRelayrTx = async (paymentInfo) => {
  // paymentInfo: { target, calldata, amount, chain }
  if (!paymentInfo || !paymentInfo.target || !paymentInfo.calldata || paymentInfo.amount === undefined) {
    throw new Error("Invalid Relayr payment details.");
  }
  // Switch wallet BEFORE creating BrowserProvider/Signer so ethers v6 binds to the target chain.
  await ensureWalletOnChain(paymentInfo.chain);
  const signer = await getSigner();
  const tx = await signer.sendTransaction({
    to: paymentInfo.target,
    data: paymentInfo.calldata,
    value: BigInt(paymentInfo.amount),
  });
  return tx;
}

const waitAbortable = (ms, signal) => new Promise((resolve) => {
  if (signal?.aborted) return resolve();
  const timer = setTimeout(() => {
    signal?.removeEventListener("abort", onAbort);
    resolve();
  }, ms);
  const onAbort = () => {
    clearTimeout(timer);
    resolve();
  };
  signal?.addEventListener("abort", onAbort, { once: true });
});

const pollRelayrBundleStatus = async (bundleUuid, callback, signal = null) => {
  let done = false;
  let retryCount = 0;
  const maxRetries = 10;

  while (!done && !signal?.aborted) {
    try {
      const res = await fetch(`https://api.relayr.ba5ed.com/v1/bundle/${bundleUuid}`, signal ? { signal } : undefined);

      if (!res.ok) {
        throw new Error(`HTTP ${res.status}: ${res.statusText}`);
      }

      const bundleStatus = await res.json();
      if (signal?.aborted) break;

      try {
        callback(bundleStatus);
      } catch (callbackErr) {
        // Handle callback errors silently
      }

      retryCount = 0;

      const txs = Array.isArray(bundleStatus?.transactions) ? bundleStatus.transactions : [];
      done = txs.length > 0 && txs.every(tx => {
        const st = tx.status?.state;
        return st === 'Success' || st === 'Failed' || st === 'Cancelled';
      });
      if (done) {
        break;
      }
      await waitAbortable(3000, signal);
    } catch (err) {
      if (signal?.aborted || err?.name === "AbortError") break;
      retryCount++;

      if (retryCount <= maxRetries) {
        try {
          callback({
            transactions: [],
            error: `Checking deployment status... (${retryCount}/${maxRetries})`,
            retrying: true,
          });
        } catch (callbackErr) {
          console.error('Error in retry callback:', callbackErr);
        }
        const retryDelay = Math.min(1000 * Math.pow(2, retryCount - 1), 10000);
        await waitAbortable(retryDelay, signal);
      } else {
        try {
          callback({
            transactions: [],
            error: 'Checking deployment status periodically...',
            retrying: true,
          });
        } catch (callbackErr) {
          console.error('Error in max retry callback:', callbackErr);
        }
        await waitAbortable(30000, signal);
        retryCount = 0;
      }
    }
  }
}
