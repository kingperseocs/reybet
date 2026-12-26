import { createPrivateKey, createPublicKey, KeyObject } from 'node:crypto';
import { readFileSync } from 'node:fs';

const MIN_KEY_BITS = 2048;

/** Clave pública en formato JSON Web Key (RFC 7517). */
export interface PublicJwk {
  kty: 'RSA';
  use: 'sig';
  alg: 'RS256';
  kid: string;
  n: string;
  e: string;
}

/** Clave RSA con la que identity firma los tokens. */
export class SigningKey {
  private constructor(
    readonly privateKey: KeyObject,
    readonly keyId: string,
  ) {}

  /** Lee el archivo PEM que genera "go run ./cmd/keygen" en betting. */
  static fromFile(path: string, keyId: string): SigningKey {
    return SigningKey.fromPem(readFileSync(path, 'utf8'), keyId);
  }

  static fromPem(pem: string, keyId: string): SigningKey {
    const privateKey = createPrivateKey(pem);
    if (privateKey.asymmetricKeyType !== 'rsa') {
      throw new Error('la clave privada debe ser RSA');
    }
    const bits = privateKey.asymmetricKeyDetails?.modulusLength ?? 0;
    if (bits < MIN_KEY_BITS) {
      throw new Error(`la clave RSA tiene ${bits} bits; el mínimo es ${MIN_KEY_BITS}`);
    }
    return new SigningKey(privateKey, keyId);
  }

  /** Solo la parte PÚBLICA: es lo que se publica en el JWKS. */
  publicJwk(): PublicJwk {
    const { n, e } = createPublicKey(this.privateKey).export({ format: 'jwk' });
    if (!n || !e) {
      throw new Error('no se pudo exportar la clave pública');
    }
    return { kty: 'RSA', use: 'sig', alg: 'RS256', kid: this.keyId, n, e };
  }
}