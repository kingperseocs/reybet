import { DomainError } from './users.errors';
import { NewUserParams, User, validateNewUser } from './user';

const NOW = new Date('2026-12-24T12:00:00Z');

// Datos ficticios: nunca usar datos reales en tests.
function validParams(overrides: Partial<NewUserParams> = {}): NewUserParams {
  return {
    documentType: 'DNI',
    documentNumber: '12345678',
    firstName: 'Ana',
    lastName: 'Pérez',
    birthDate: new Date('1995-01-15'),
    email: 'ana@example.com',
    phone: '987654321',
    ...overrides,
  };
}

describe('validateNewUser', () => {
  it('normaliza los datos válidos', () => {
    const data = validateNewUser(
      validParams({
        documentNumber: ' 12345678 ',
        firstName: '  Ana ',
        email: '  ANA@Example.COM ',
        phone: ' 987654321 ',
      }),
      NOW,
    );

    expect(data.documentNumber).toBe('12345678');
    expect(data.firstName).toBe('Ana');
    expect(data.email).toBe('ana@example.com');
    expect(data.phone).toBe('987654321');
  });

  it('acepta CE y pasaporte con 6 a 12 letras o números', () => {
    expect(() => validateNewUser(validParams({ documentType: 'CE', documentNumber: 'AB1234' }), NOW)).not.toThrow();
    expect(() =>
      validateNewUser(validParams({ documentType: 'PASSPORT', documentNumber: 'X12345678901' }), NOW),
    ).not.toThrow();
  });

  it('acepta a quien cumple 18 años justo hoy', () => {
    expect(() => validateNewUser(validParams({ birthDate: new Date('2008-12-24') }), NOW)).not.toThrow();
  });

  it.each<[string, Partial<NewUserParams>, string]>([
    ['DNI con 7 dígitos', { documentNumber: '1234567' }, 'invalid_document'],
    ['DNI con letras', { documentNumber: '1234567A' }, 'invalid_document'],
    ['CE muy corto', { documentType: 'CE', documentNumber: 'AB12' }, 'invalid_document'],
    ['tipo de documento desconocido', { documentType: 'RUC' }, 'invalid_document'],
    ['nombre vacío', { firstName: '   ' }, 'invalid_name'],
    ['apellido vacío', { lastName: '' }, 'invalid_name'],
    ['email sin @', { email: 'ana.example.com' }, 'invalid_email'],
    ['teléfono que no empieza con 9', { phone: '887654321' }, 'invalid_phone'],
    ['teléfono con 8 dígitos', { phone: '98765432' }, 'invalid_phone'],
    ['fecha inválida', { birthDate: new Date('no-es-fecha') }, 'invalid_birth_date'],
    ['cumple 18 mañana', { birthDate: new Date('2008-12-25') }, 'underage'],
  ])('rechaza: %s', (_name, overrides, expectedCode) => {
    let caught: unknown;
    try {
      validateNewUser(validParams(overrides), NOW);
    } catch (err) {
      caught = err;
    }

    expect(caught).toBeInstanceOf(DomainError);
    expect((caught as DomainError).code).toBe(expectedCode);
  });
});

describe('User.register', () => {
  it('crea un usuario activo con su id y hash', () => {
    const data = validateNewUser(validParams(), NOW);
    const user = User.register(data, 'id-1', 'hash-falso', NOW);

    expect(user.id).toBe('id-1');
    expect(user.passwordHash).toBe('hash-falso');
    expect(user.status).toBe('active');
    expect(user.isActive()).toBe(true);
    expect(user.createdAt).toEqual(NOW);
  });
});