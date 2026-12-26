import { generateKeyPairSync } from 'node:crypto';
import { createLocalJWKSet, decodeProtectedHeader, jwtVerify } from 'jose';
import { JwtTokenIssuer } from './jwt-token-issuer';
import { SigningKey } from './signing-key';

const NOW = new Date('2026-12-24T12:00:00Z');

// Clave generada solo para el test: nunca se usa una clave real.
function newPem(bits: number): string {
  return generateKeyPairSync('rsa', {
    modulusLength: bits,
    publicKeyEncoding: { type: 'spki', format: 'pem' },
    privateKeyEncoding: { type: 'pkcs8', format: 'pem' },
  }).privateKey;
}

describe('JwtTokenIssuer', () => {
  const key = SigningKey.fromPem(newPem(2048), 'kid-de-prueba');

  it('firma un token que se verifica SOLO con la clave pública', async () => {
    const { token, expiresInSeconds } = await new JwtTokenIssuer(key, () => NOW).issue('ana-id');

    // Así lo verifican los demás servicios: con el JWKS, sin la clave privada.
    const { payload } = await jwtVerify(token, createLocalJWKSet({ keys: [key.publicJwk()] }), {
      algorithms: ['RS256'],
      issuer: 'reybet',
      currentDate: NOW,
    });

    const iat = NOW.getTime() / 1000;
    expect(payload).toEqual({ sub: 'ana-id', iss: 'reybet', iat, exp: iat + 900 });
    expect(decodeProtectedHeader(token)).toEqual({ alg: 'RS256', kid: 'kid-de-prueba', typ: 'JWT' });
    expect(expiresInSeconds).toBe(900);
  });
});

describe('SigningKey', () => {
  it('el JWK publicado no contiene ninguna parte privada', () => {
    const jwk = SigningKey.fromPem(newPem(2048), 'kid-de-prueba').publicJwk();

    expect(Object.keys(jwk).sort()).toEqual(['alg', 'e', 'kid', 'kty', 'n', 'use']);
  });

  it('rechaza claves de menos de 2048 bits', () => {
    expect(() => SigningKey.fromPem(newPem(1024), 'kid')).toThrow('el mínimo es 2048');
  });
});