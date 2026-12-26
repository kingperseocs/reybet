import { ApiProperty } from '@nestjs/swagger';
import { IsString } from 'class-validator';
import { DOCUMENT_TYPES } from '../domain/user';

/**
 * JSON que llega en POST /users.
 * Aquí solo se revisa la FORMA (que existan y sean texto). Las reglas viven en el dominio.
 */
export class RegisterUserRequest {
  @ApiProperty({ enum: DOCUMENT_TYPES, example: 'DNI' })
  @IsString()
  document_type!: string;

  @ApiProperty({ example: '12345678', description: 'DNI: 8 dígitos. CE y PASSPORT: 6 a 12 letras o números.' })
  @IsString()
  document_number!: string;

  @ApiProperty({ example: 'Ana' })
  @IsString()
  first_name!: string;

  @ApiProperty({ example: 'Pérez' })
  @IsString()
  last_name!: string;

  @ApiProperty({ format: 'date', example: '1995-01-15', description: 'AAAA-MM-DD. Mayor de 18 años.' })
  @IsString()
  birth_date!: string;

  @ApiProperty({ format: 'email', example: 'ana@example.com' })
  @IsString()
  email!: string;

  @ApiProperty({ example: '987654321', description: 'Celular peruano: 9 dígitos y empieza con 9.' })
  @IsString()
  phone!: string;

  @ApiProperty({ format: 'password', example: 'clave-de-prueba', description: 'De 8 a 72 caracteres.' })
  @IsString()
  password!: string;
}