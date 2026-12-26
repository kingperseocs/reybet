import { SignJWT } from 'jose';
import { AccessToken, TokenIssuer } from '../application/ports';
import { SigningKey } from './signing-key';

/** Mismo emisor que espera betting (internal/platform/token/jwt.go). */
export const TOKEN_ISSUER = 'reybet';
const TOKEN_TTL_SECONDS = 15 * 60;

/** Implementa el puerto TokenIssuer con JWT RS256. */
export class JwtTokenIssuer implements TokenIssuer {
  constructor(
    private readonly key: SigningKey,
    private readonly now: () => Date = () => new Date(),
  ) {}

  async issue(userId: string): Promise<AccessToken> {
    const issuedAt = Math.floor(this.now().getTime() / 1000);

    const token = await new SignJWT()
      .setProtectedHeader({ alg: 'RS256', kid: this.key.keyId, typ: 'JWT' })
      .setSubject(userId)
      .setIssuer(TOKEN_ISSUER)
      .setIssuedAt(issuedAt)
      .setExpirationTime(issuedAt + TOKEN_TTL_SECONDS)
      .sign(this.key.privateKey);

    return { token, expiresInSeconds: TOKEN_TTL_SECONDS };
  }
}