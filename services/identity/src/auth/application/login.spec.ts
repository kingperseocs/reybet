import { User, UserStatus } from '../../users/domain/user';
import { Login } from './login';
import { AccessToken, PasswordComparer, TokenIssuer, UserFinder } from './ports';

const NOW = new Date('2026-12-24T12:00:00Z');

function ana(status: UserStatus = 'active'): User {
  return User.restore({
    id: 'ana-id',
    documentType: 'DNI',
    documentNumber: '12345678',
    firstName: 'Ana',
    lastName: 'Pérez',
    birthDate: new Date('1995-01-15'),
    email: 'ana@example.com',
    phone: '987654321',
    passwordHash: 'hash-real',
    status,
    createdAt: NOW,
    updatedAt: NOW,
  });
}

class FakeFinder implements UserFinder {
  constructor(private readonly user: User) {}

  findByEmail(email: string): Promise<User | null> {
    return Promise.resolve(email === this.user.email ? this.user : null);
  }
}

/** Acepta solo la contraseña "correcta" contra "hash-real", y cuenta las llamadas. */
class FakeComparer implements PasswordComparer {
  calls = 0;

  compare(plain: string, hash: string): Promise<boolean> {
    this.calls++;
    return Promise.resolve(plain === 'correcta' && hash === 'hash-real');
  }
}

class FakeIssuer implements TokenIssuer {
  issue(userId: string): Promise<AccessToken> {
    return Promise.resolve({ token: `token-de-${userId}`, expiresInSeconds: 900 });
  }
}

describe('Login', () => {
  it('con credenciales correctas devuelve un token, sin importar mayúsculas ni espacios en el email', async () => {
    const login = new Login(new FakeFinder(ana()), new FakeComparer(), new FakeIssuer(), 'hash-falso');

    await expect(login.execute('  ANA@Example.com ', 'correcta')).resolves.toEqual({
      token: 'token-de-ana-id',
      expiresInSeconds: 900,
    });
  });

  it.each<[string, UserStatus, string, string, string]>([
    ['contraseña incorrecta', 'active', 'ana@example.com', 'otra', 'invalid_credentials'],
    ['email inexistente', 'active', 'nadie@example.com', 'correcta', 'invalid_credentials'],
    ['cuenta suspendida', 'suspended', 'ana@example.com', 'correcta', 'account_inactive'],
    ['cuenta autoexcluida', 'self_excluded', 'ana@example.com', 'correcta', 'account_inactive'],
    ['suspendida y contraseña incorrecta', 'suspended', 'ana@example.com', 'otra', 'invalid_credentials'],
  ])('rechaza: %s', async (_name, status, email, password, code) => {
    const comparer = new FakeComparer();
    const login = new Login(new FakeFinder(ana(status)), comparer, new FakeIssuer(), 'hash-falso');

    await expect(login.execute(email, password)).rejects.toMatchObject({ code });
    expect(comparer.calls).toBe(1); // también cuando el email no existe
  });
});