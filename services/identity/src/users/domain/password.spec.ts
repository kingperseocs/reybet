import { validatePassword } from './password';
import { WeakPasswordError } from './users.errors';

describe('validatePassword', () => {
  it.each([
    ['8 caracteres', 'a'.repeat(8)],
    ['72 caracteres', 'a'.repeat(72)],
  ])('acepta: %s', (_name, plain) => {
    expect(() => validatePassword(plain)).not.toThrow();
  });

  it.each([
    ['7 caracteres', 'a'.repeat(7)],
    ['73 caracteres', 'a'.repeat(73)],
    ['37 eñes, que ocupan 74 bytes', 'ñ'.repeat(37)],
  ])('rechaza: %s', (_name, plain) => {
    expect(() => validatePassword(plain)).toThrow(WeakPasswordError);
  });
});