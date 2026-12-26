import { INestApplication } from '@nestjs/common';
import { Test, TestingModule } from '@nestjs/testing';
import request from 'supertest';
import { App } from 'supertest/types';
import { DataSource } from 'typeorm';
import { AppModule } from '../src/app.module';
import { setupApp } from '../src/app.setup';
import { setupSwagger } from '../src/swagger.setup';

const validBody = {
  document_type: 'DNI',
  document_number: '12345678',
  first_name: 'Ana',
  last_name: 'Pérez',
  birth_date: '1995-01-15',
  email: 'ana@example.com',
  phone: '987654321',
  password: 'clave-de-prueba',
};

describe('identity (e2e)', () => {
  let app: INestApplication<App>;
  let db: DataSource;

  beforeAll(async () => {
    const moduleFixture: TestingModule = await Test.createTestingModule({
      imports: [AppModule],
    }).compile();

    app = moduleFixture.createNestApplication();
    setupApp(app);
    setupSwagger(app);
    await app.init();

    db = app.get(DataSource);
    await db.runMigrations();
  });

  beforeEach(async () => {
    await db.query('TRUNCATE users');
  });

  afterAll(async () => {
    await app?.close();
  });

  const register = (body: object) =>
    request(app.getHttpServer()).post('/users').send(body);

  it('GET /health responde ok', async () => {
    await request(app.getHttpServer())
      .get('/health')
      .expect(200)
      .expect({ status: 'ok' });
  });

  it('POST /users crea el usuario y solo devuelve los campos permitidos', async () => {
    const res = await register(validBody).expect(201);
    const body = res.body as Record<string, unknown>;

    expect(Object.keys(body).sort()).toEqual([
      'created_at',
      'document_type',
      'email',
      'first_name',
      'id',
      'last_name',
      'status',
    ]);
    expect(body).toMatchObject({
      first_name: 'Ana',
      email: 'ana@example.com',
      status: 'active',
    });
  });

  it.each<[string, object, number, string]>([
    ['campo faltante', { ...validBody, email: undefined }, 400, 'invalid_json'],
    [
      'campo desconocido',
      { ...validBody, is_admin: true },
      400,
      'invalid_json',
    ],
    [
      'tipo incorrecto',
      { ...validBody, phone: 987654321 },
      400,
      'invalid_json',
    ],
    [
      'DNI inválido',
      { ...validBody, document_number: '123' },
      422,
      'invalid_document',
    ],
    [
      'fecha que no existe',
      { ...validBody, birth_date: '1995-02-30' },
      422,
      'invalid_birth_date',
    ],
    [
      'menor de edad',
      { ...validBody, birth_date: '2020-01-01' },
      422,
      'underage',
    ],
    [
      'contraseña débil',
      { ...validBody, password: 'corta' },
      422,
      'weak_password',
    ],
  ])('POST /users rechaza: %s', async (_name, body, status, code) => {
    const res = await register(body).expect(status);

    expect(res.body).toMatchObject({ error: { code } });
  });

  it('POST /users rechaza un JSON mal escrito', async () => {
    const res = await request(app.getHttpServer())
      .post('/users')
      .set('Content-Type', 'application/json')
      .send('{"email": ')
      .expect(400);

    expect(res.body).toEqual({
      error: {
        code: 'invalid_json',
        message: 'el cuerpo debe ser un JSON válido',
      },
    });
  });

  it('POST /users responde 409 si el email o el documento ya existen', async () => {
    await register(validBody).expect(201);

    const sameEmail = await register({
      ...validBody,
      document_number: '87654321',
    }).expect(409);
    expect(sameEmail.body).toMatchObject({ error: { code: 'email_taken' } });

    const sameDocument = await register({
      ...validBody,
      email: 'luis@example.com',
    }).expect(409);
    expect(sameDocument.body).toMatchObject({
      error: { code: 'document_taken' },
    });
  });

  it('GET /openapi.json documenta todas las respuestas de POST /users', async () => {
    const res = await request(app.getHttpServer())
      .get('/openapi.json')
      .expect(200);
    const doc = res.body as {
      paths: Record<string, { post: { responses: object } }>;
    };

    expect(Object.keys(doc.paths['/users'].post.responses).sort()).toEqual([
      '201',
      '400',
      '409',
      '422',
    ]);
  });
});
