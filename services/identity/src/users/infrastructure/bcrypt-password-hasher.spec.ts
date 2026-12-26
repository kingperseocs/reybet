import { BcryptPasswordHasher } from './bcrypt-password-hasher';

// Hash de 'clave-de-prueba' con prefijo $2a$, el que genera Go en betting.
const GO_STYLE_HASH = '$2a$04$aXugtZcaJ6NJiYj985BWX.TSMweRViDhQdbnRrKiwmmsgltxCm1NS';

describe('BcryptPasswordHasher', () => {
  it('genera un hash que solo coincide con la contraseña correcta', async () => {
    const hasher = new BcryptPasswordHasher(4); // costo bajo: el test corre rápido

    const result = await hasher.hash('clave-de-prueba');

    expect(result).not.toContain('clave-de-prueba');
    await expect(hasher.compare('clave-de-prueba', result)).resolves.toBe(true);
    await expect(hasher.compare('otra-clave', result)).resolves.toBe(false);
  });

  it('usa costo 12 por defecto, igual que betting', async () => {
    const result = await new BcryptPasswordHasher().hash('clave-de-prueba');

    expect(result).toMatch(/^\$2b\$12\$/);
  });

  it('acepta los hashes $2a$ de los usuarios que ya existen en betting', async () => {
    const hasher = new BcryptPasswordHasher();

    await expect(hasher.compare('clave-de-prueba', GO_STYLE_HASH)).resolves.toBe(true);
    await expect(hasher.compare('otra-clave', GO_STYLE_HASH)).resolves.toBe(false);
  });
});