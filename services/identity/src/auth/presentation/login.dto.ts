import { ApiProperty } from '@nestjs/swagger';
import { IsString } from 'class-validator';

export class LoginRequest {
  @ApiProperty({ format: 'email', example: 'ana@example.com' })
  @IsString()
  email!: string;

  @ApiProperty({ format: 'password', example: 'clave-de-prueba' })
  @IsString()
  password!: string;
}

export class LoginResponse {
  @ApiProperty({ description: 'JWT RS256' })
  access_token!: string;

  @ApiProperty({ example: 'Bearer' })
  token_type!: string;

  @ApiProperty({ example: 900, description: 'Segundos hasta que vence.' })
  expires_in!: number;
}