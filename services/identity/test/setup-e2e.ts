// Corre ANTES de cargar la app: la apunta a la base de pruebas.
// Los e2e vacían la tabla users, así que solo se acepta una base que termine en _test.
const url = process.env.TEST_DATABASE_URL;
if (!url || !new URL(url).pathname.endsWith('_test')) {
  throw new Error('TEST_DATABASE_URL es obligatoria y debe apuntar a una base que termine en _test');
}
process.env.DATABASE_URL = url;