import { User } from '../domain/user';
import {
  EmailTakenError,
  InvalidDocumentError,
  WeakPasswordError,
} from '../domain/users.errors';
import { PasswordHasher, UserRepository } from './ports';
import { RegisterUser, RegisterUserInput } from './register-user';

const NOW = new Date('2026-12-24T12:00:00Z');

class FakeUsers implements UserRepository {
  readonly saved: User[] = [];
  error?: Error;

  create(user: User): Promise<void> {
    if (this.error) {
      return Promise.reject(this.error);
    }
    this.saved.push(user);
    return Promise.resolve();
  }
}

class FakeHasher implements PasswordHasher {
  calls = 0;

  hash(plain: string): Promise<string> {
    this.calls++;
    return Promise.resolve(`hash-de-${plain.length}`);
  }
}

function validInput(overrides: Partial<RegisterUserInput> = {}): RegisterUserInput {
  return {
    documentType: 'DNI',
    documentNumber: '12345678',
    firstName: 'Ana',
    lastName: 'Pérez',
    birthDate: new Date('1995-01-15'),
    email: 'ANA@example.com',
    phone: '987654321',
    password: 'clave-de-prueba',
    ...overrides,
  };
}

describe('RegisterUser', () => {
  let users: FakeUsers;
  let hasher: FakeHasher;
  let registerUser: RegisterUser;

  beforeEach(() => {
    users = new FakeUsers();
    hasher = new FakeHasher();
    registerUser = new RegisterUser(users, hasher, () => NOW);
  });

  it('guarda el usuario con el hash, nunca con la contraseña', async () => {
    const user = await registerUser.execute(validInput());

    expect(users.saved).toEqual([user]);
    expect(user.id).toMatch(/^[0-9a-f-]{36}$/);
    expect(user.email).toBe('ana@example.com');
    expect(user.passwordHash).toBe('hash-de-15');
    expect(user.createdAt).toEqual(NOW);
    expect(JSON.stringify(user)).not.toContain('clave-de-prueba');
  });

  it('con datos inválidos no gasta un hash ni guarda', async () => {
    await expect(registerUser.execute(validInput({ documentNumber: '123' }))).rejects.toThrow(
      InvalidDocumentError,
    );
    expect(hasher.calls).toBe(0);
    expect(users.saved).toHaveLength(0);
  });

  it('con contraseña débil no gasta un hash ni guarda', async () => {
    await expect(registerUser.execute(validInput({ password: 'corta' }))).rejects.toThrow(
      WeakPasswordError,
    );
    expect(hasher.calls).toBe(0);
    expect(users.saved).toHaveLength(0);
  });

  it('si el email ya existe, devuelve ese error', async () => {
    users.error = new EmailTakenError();

    await expect(registerUser.execute(validInput())).rejects.toThrow(EmailTakenError);
  });
});