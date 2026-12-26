import { DomainError } from "../../users/domain/users.errors";

export class InvalidCredentialsError extends DomainError {
  readonly code = 'invalid_credentials';
  constructor() {
    super('email o contraseña incorrectos');
  }
}

export class AccountInactiveError extends DomainError {
  readonly code = 'account_inactive';
  constructor() {
    super('la cuenta no está activa');
  }
}