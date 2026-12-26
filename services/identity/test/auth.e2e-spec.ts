import { INestApplication } from '@nestjs/common';
import { Test, TestingModule } from '@nestjs/testing';
import { createLocalJWKSet, JSONWebKeySet, jwtVerify } from 'jose';
import request from 'supertest';
import { App } from 'supertest/types';
import { DataSource } from 'typeorm';
import { AppModule } from '../src/app.module';
import { setupApp } from '../src/app.setup';

const EMAIL = 'ana@example.com';
const PASSWORD = 'clave-de-prueba';

describe('autenticación (e2e)', () => {
  let app: INestApplication<App>;
  let db: DataSource;
  let userId: string;

  beforeAll(async () => {
    const moduleFixture: TestingModule = await Test.createTestingModule({
      imports: [AppModule],
    }).compile();

    app = moduleFixture.createNestApplication();
    setupApp(app);
    await app.init();

    db = app.get(DataSource);
    await db.runMigrations();
  });

  beforeEach(async () => {
    await db.query('TRUNCATE users');
    const res = await request(app.getHttpServer())
      .post('/users')
      .send({
        document_type: 'DNI',
        document_number: '12345678',
        first_name: 'Ana',
        last_name: 'Pérez',
        birth_date: '1995-01-15',
        email: EMAIL,
        phone: '987654321',
        password: PASSWORD,
      })
      .expect(201);
    userId = (res.body as { id: string }).id;
  });

  afterAll(async () => {
    await app?.close();
  });

  const login = (body: object) => request(app.getHttpServer()).post('/auth/login').send(body);

  it('entrega un token que se verifica con el JWKS publicado', async () => {
    const res = await login({ email: EMAIL, password: PASSWORD }).expect(200);
    const body = res.body as { access_token: string; token_type: string; expires_in: number };
    expect(body).toMatchObject({ token_type: 'Bearer', expires_in: 900 });

    const jwks = await request(app.getHttpServer()).get('/.well-known/jwks.json').expect(200);
    const { payload } = await jwtVerify(
      body.access_token,
      createLocalJWKSet(jwks.body as JSONWebKeySet),
      { issuer: 'reybet', algorithms: ['RS256'] },
    );
    expect(payload.sub).toBe(userId);
  });

  it('responde exactamente lo mismo si falla la contraseña o si el email no existe', async () => {
    const wrongPassword = await login({ email: EMAIL, password: 'otra-clave' }).expect(401);
    const unknownEmail = await login({ email: 'nadie@example.com', password: PASSWORD }).expect(401);

    expect(wrongPassword.body).toMatchObject({ error: { code: 'invalid_credentials' } });
    expect(unknownEmail.body).toEqual(wrongPassword.body);
  });

  it('responde 403 si la cuenta está autoexcluida', async () => {
    await db.query("UPDATE users SET status = 'self_excluded'");

    const res = await login({ email: EMAIL, password: PASSWORD }).expect(403);
    expect(res.body).toMatchObject({ error: { code: 'account_inactive' } });
  });

  it('responde 400 si falta la contraseña', async () => {
    const res = await login({ email: EMAIL }).expect(400);
    expect(res.body).toMatchObject({ error: { code: 'invalid_json' } });
  });
});