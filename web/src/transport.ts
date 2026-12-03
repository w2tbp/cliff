import { gcm } from "@noble/ciphers/aes.js";
import { x25519 } from "@noble/curves/ed25519.js";
import { hkdf } from "@noble/hashes/hkdf.js";
import { sha256 } from "@noble/hashes/sha2.js";

interface CryptoParams {
  enabled: boolean;
  algorithm: string | null;
  publicKey: string | null;
}

const HKDF_SALT = new Uint8Array(32);
const HKDF_INFO = new TextEncoder().encode("cliff-transport-v2");

export async function encryptPayload(
  path: string,
  method: string,
  body: string,
): Promise<string> {
  const params = await loadParams();
  if (!params.enabled || !params.publicKey) return body;
  const serverKey = fromBase64(params.publicKey);
  const ephemeralSecret = x25519.utils.randomSecretKey();
  const ephemeralPublic = x25519.getPublicKey(ephemeralSecret);
  const shared = x25519.getSharedSecret(ephemeralSecret, serverKey);
  const key = hkdf(sha256, shared, HKDF_SALT, HKDF_INFO, 32);
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const aad = new TextEncoder().encode(`${method} ${path}`);
  const ct = gcm(key, iv, aad).encrypt(new TextEncoder().encode(body));
  return JSON.stringify({
    v: 2,
    epk: toBase64(ephemeralPublic),
    iv: toBase64(iv),
    ct: toBase64(ct),
  });
}

async function loadParams(): Promise<CryptoParams> {
  const response = await fetch("/api/v1/crypto/params", {
    credentials: "same-origin",
    cache: "no-store",
  });
  if (!response.ok) throw new Error("无法读取传输加密参数");
  const envelope = (await response.json()) as { data: CryptoParams };
  return envelope.data;
}

function toBase64(bytes: Uint8Array): string {
  let binary = "";
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary);
}

function fromBase64(value: string): Uint8Array {
  const binary = atob(value);
  const bytes = new Uint8Array(binary.length);
  for (let index = 0; index < binary.length; index += 1)
    bytes[index] = binary.charCodeAt(index);
  return bytes;
}
