import { User } from '../domain/user';

/** Lo que la API devuelve de un usuario. Sin contraseña, hash, documento ni teléfono. */
export class UserResponse {
  id!: string;
  document_type!: string;
  first_name!: string;
  last_name!: string;
  email!: string;
  status!: string;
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