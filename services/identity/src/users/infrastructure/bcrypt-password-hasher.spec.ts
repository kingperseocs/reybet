import { compare } from 'bcrypt';
import { BcryptPasswordHasher } from './bcrypt-password-hasher';

describe('BcryptPasswordHasher', () => {
  it('genera un hash que solo coincide con la contraseña correcta', async () => {
    const hasher = new BcryptPasswordHasher(4); // costo bajo: el test corre rápido

    const result = await hasher.hash('clave-de-prueba');

    expect(result).not.toContain('clave-de-prueba');
    await expect(compare('clave-de-prueba', result)).resolves.toBe(true);
    await expect(compare('otra-clave', result)).resolves.toBe(false);
  });

  it('usa costo 12 por defecto, igual que betting', async () => {
    const result = await new BcryptPasswordHasher().hash('clave-de-prueba');

    expect(result).toMatch(/^\$2b\$12\$/);
  });
});