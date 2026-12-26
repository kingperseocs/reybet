import { ApiProperty } from '@nestjs/swagger';
import { DOCUMENT_TYPES, User, USER_STATUSES } from '../domain/user';

/** Lo que la API devuelve de un usuario. Sin contraseña, hash, documento ni teléfono. */
export class UserResponse {
  @ApiProperty({ format: 'uuid' })
  id!: string;

  @ApiProperty({ enum: DOCUMENT_TYPES, example: 'DNI' })
  document_type!: string;

  @ApiProperty({ example: 'Ana' })
  first_name!: string;

  @ApiProperty({ example: 'Pérez' })
  last_name!: string;

  @ApiProperty({ format: 'email', example: 'ana@example.com' })
  email!: string;

  @ApiProperty({ enum: USER_STATUSES, example: 'active' })
  status!: string;

  @ApiProperty({ format: 'date-time' })
  created_at!: string;

  static from(user: User): UserResponse {
    return {
      id: user.id,
      document_type: user.documentType,
      first_name: user.firstName,
      last_name: user.lastName,
      email: user.email,
      status: user.status,
      created_at: user.createdAt.toISOString(),
    };
  }
}