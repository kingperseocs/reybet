import { Controller, Get, Header } from '@nestjs/common';
import { ApiOperation, ApiTags } from '@nestjs/swagger';
import { PublicJwk, SigningKey } from '../infrastructure/signing-key';

@ApiTags('Autenticación')
@Controller('.well-known')
export class JwksController {
  constructor(private readonly key: SigningKey) {}

  /** Claves públicas con las que los demás servicios verifican los tokens. */
  @Get('jwks.json')
  @Header('Cache-Control', 'public, max-age=300')
  @ApiOperation({ summary: 'Claves públicas (JWKS)' })
  jwks(): { keys: PublicJwk[] } {
    return { keys: [this.key.publicJwk()] };
  }
}