import { describe, expect, it } from 'vitest';
import { computeAuthProof } from './crypto';
import { formatDeviceId, normalizeDeviceId } from './protocol';

describe('Web Crypto challenge-response matches Go vector', () => {
  it('produces exact same HMAC-SHA256 proof as pkg/protocol/protocol_test.go', async () => {
    const proof = await computeAuthProof(
      'TestPass123!',
      '00112233445566778899aabbccddeeff',
      100_000,
      'fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210',
      'sess-vector-001'
    );
    expect(proof).toBe('4cc46d73d5e8d55a68bced3bae920779e27265088d9c862f8661445b2adebfa7');
  });

  it('formats and normalizes 9-digit device IDs', () => {
    expect(normalizeDeviceId('123-456 789')).toBe('123456789');
    expect(formatDeviceId('123456789')).toBe('123 456 789');
  });
});
