import { compare, hash } from 'bcrypt';
import { PasswordComparer } from '../../auth/application/ports';
import { PasswordHasher } from '../application/ports';

export class BcryptPasswordHasher implements PasswordHasher, PasswordComparer {

  constructor(private readonly cost: number = 12) {}

  hash(plain: string): Promise<string> {
    return hash(plain, this.cost);
  }

  compare(plain: string, hashed: string): Promise<boolean> {
    return compare(plain, hashed);
  }
}