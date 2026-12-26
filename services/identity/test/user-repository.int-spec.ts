import { randomUUID } from 'node:crypto';
import { DataSource } from 'typeorm';
import { databaseOptions } from '../src/database/database.options';
import { NewUserParams, User, validateNewUser } from '../src/users/domain/user';
import {
  DocumentTakenError,
  EmailTakenError,
} from '../src/users/domain/users.errors';
import { TypeOrmUserRepository } from '../src/users/infrastructure/typeorm-user.repository';
import { UserEntity } from '../src/users/infrastructure/user.entity';
import { OutboxEntity, USER_REGISTERED } from '../src/outbox/outbox.entity';

const NOW = new Date('2026-12-24T12:00:00Z');

/** Este test VACÍA la tabla users: solo acepta una base que termine en _test. */
function testDatabaseUrl(): string {
  const url = process.env.TEST_DATABASE_URL;
  if (!url) {
    throw new Error('TEST_DATABASE_URL es obligatoria');
  }
  if (!new URL(url).pathname.endsWith('_test')) {
    throw new Error(
      'TEST_DATABASE_URL debe apuntar a una base que termine en _test',
    );
  }
  return url;
}

function newUser(overrides: Partial<NewUserParams> = {}): User {
  const data = validateNewUser(
    {
      documentType: 'DNI',
      documentNumber: '12345678',
      firstName: 'Ana',
      lastName: 'Pérez',
      birthDate: new Date('1995-01-15'),
      email: 'ana@example.com',
      phone: '987654321',
      ...overrides,
    },
    NOW,
  );
  return User.register(data, randomUUID(), 'hash-falso', NOW);
}

describe('TypeOrmUserRepository (integración)', () => {
  let db: DataSource;
  let repo: TypeOrmUserRepository;

  beforeAll(async () => {
    db = await new DataSource(databaseOptions(testDatabaseUrl())).initialize();
    await db.runMigrations();
    repo = new TypeOrmUserRepository(db.getRepository(UserEntity));
  });

  beforeEach(async () => {
    await db.query('TRUNCATE users, outbox');
  });

  afterAll(async () => {
    await db?.destroy();
  });

  it('guarda todos los campos', async () => {
    const user = newUser();
    await repo.create(user);

    const row = await db
      .getRepository(UserEntity)
      .findOneByOrFail({ id: user.id });
    expect(row).toEqual({
      id: user.id,
      documentType: 'DNI',
      documentNumber: '12345678',
      firstName: 'Ana',
      lastName: 'Pérez',
      birthDate: '1995-01-15',
      email: 'ana@example.com',
      phone: '987654321',
      passwordHash: 'hash-falso',
      status: 'active',
      createdAt: NOW,
      updatedAt: NOW,
    });
  });

  it('rechaza un email repetido', async () => {
    await repo.create(newUser());

    await expect(
      repo.create(newUser({ documentNumber: '87654321' })),
    ).rejects.toThrow(EmailTakenError);
  });

  it('rechaza un documento repetido', async () => {
    await repo.create(newUser());

    await expect(
      repo.create(newUser({ email: 'luis@example.com' })),
    ).rejects.toThrow(DocumentTakenError);
  });

  it('con 10 registros simultáneos del mismo email, solo entra uno', async () => {
    const attempts = Array.from({ length: 10 }, (_, i) =>
      repo.create(newUser({ documentNumber: String(10_000_000 + i) })),
    );
    const results = await Promise.allSettled(attempts);

    const failed = results.filter((r) => r.status === 'rejected');
    expect(failed).toHaveLength(9);
    for (const r of failed) {
      expect(r.reason).toBeInstanceOf(EmailTakenError);
    }
    await expect(db.getRepository(UserEntity).count()).resolves.toBe(1);
  });

  it('encuentra por email un usuario igual al que se guardó', async () => {
    const user = newUser();
    await repo.create(user);

    await expect(repo.findByEmail('ana@example.com')).resolves.toEqual(user);
    await expect(repo.findByEmail('nadie@example.com')).resolves.toBeNull();
  });

  
  it('guarda, junto con el usuario, el aviso para los demás servicios', async () => {
    const user = newUser();
    await repo.create(user);

    const events = await db.getRepository(OutboxEntity).find();
    expect(events).toHaveLength(1);
    expect(events[0]).toMatchObject({
      type: USER_REGISTERED,
      payload: { user_id: user.id }, // solo el id: ningún dato personal
      createdAt: NOW,
      publishedAt: null,
    });
  });

  it('si el usuario se rechaza, no queda ningún aviso', async () => {
    await repo.create(newUser());
    await expect(repo.create(newUser({ documentNumber: '87654321' }))).rejects.toThrow(
      EmailTakenError,
    );

    await expect(db.getRepository(OutboxEntity).count()).resolves.toBe(1); // solo el del primero
  });

  it('si el aviso no se puede guardar, tampoco se guarda el usuario', async () => {
    // Restricción imposible de cumplir: simula que falla el segundo INSERT.
    await db.query('ALTER TABLE outbox ADD CONSTRAINT siempre_falla CHECK (false) NOT VALID');
    try {
      await expect(repo.create(newUser())).rejects.toThrow('siempre_falla');
    } finally {
      await db.query('ALTER TABLE outbox DROP CONSTRAINT siempre_falla');
    }

    await expect(db.getRepository(UserEntity).count()).resolves.toBe(0);
  });
});
