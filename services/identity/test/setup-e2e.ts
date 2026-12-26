import { generateKeyPairSync } from 'node:crypto';
import { mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const url = process.env.TEST_DATABASE_URL;
if (!url || !new URL(url).pathname.endsWith('_test')) {
  throw new Error('TEST_DATABASE_URL es obligatoria y debe apuntar a una base que termine en _test');
}
process.env.DATABASE_URL = url;

const { privateKey } = generateKeyPairSync('rsa', {
  modulusLength: 2048,
  publicKeyEncoding: { type: 'spki', format: 'pem' },
  privateKeyEncoding: { type: 'pkcs8', format: 'pem' },
});
const keyPath = join(mkdtempSync(join(tmpdir(), 'identity-e2e-')), 'jwt_private.pem');
writeFileSync(keyPath, privateKey, { mode: 0o600 });
process.env.JWT_PRIVATE_KEY_PATH = keyPath;
process.env.JWT_KEY_ID = 'kid-e2e';
process.env.USER_EVENTS_QUEUE_URL = '';