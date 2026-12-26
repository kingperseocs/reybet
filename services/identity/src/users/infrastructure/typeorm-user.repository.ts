import { QueryFailedError, Repository } from 'typeorm';
import { UserRepository } from '../application/ports';
import { User } from '../domain/user';
import { DocumentTakenError, EmailTakenError } from '../domain/users.errors';
import { UserEntity } from './user.entity';
import { UserFinder } from '../../auth/application/ports';
import { randomUUID } from 'crypto';
import { OutboxEntity, USER_REGISTERED } from '../../outbox/outbox.entity';

const PG_UNIQUE_VIOLATION = '23505';

export class TypeOrmUserRepository implements UserRepository, UserFinder {
  constructor(private readonly rows: Repository<UserEntity>) {}

  async create(user: User): Promise<void> {
    try {
      await this.rows.manager.transaction(async (tx) => {
        await tx.insert(UserEntity, toRow(user));
        await tx.insert(OutboxEntity, {
          id: randomUUID(),
          type: USER_REGISTERED,
          payload: { user_id: user.id },
          createdAt: user.createdAt,
        });
      });
    } catch (err) {
      throw translateError(err);
    }
  }

  async findByEmail(email: string): Promise<User | null> {
    const row = await this.rows.findOneBy({ email });
    return row ? toUser(row) : null;
  }
}

function toRow(user: User): UserEntity {
  return {
    id: user.id,
    documentType: user.documentType,
    documentNumber: user.documentNumber,
    firstName: user.firstName,
    lastName: user.lastName,
    birthDate: user.birthDate.toISOString().slice(0, 10),
    email: user.email,
    phone: user.phone,
    passwordHash: user.passwordHash,
    status: user.status,
    createdAt: user.createdAt,
    updatedAt: user.updatedAt,
  };
}

function translateError(err: unknown): unknown {
  if (!(err instanceof QueryFailedError)) {
    return err;
  }
  const pg = err.driverError as { code?: string; constraint?: string };
  if (pg.code !== PG_UNIQUE_VIOLATION) {
    return err;
  }
  switch (pg.constraint) {
    case 'users_email_unique':
      return new EmailTakenError();
    case 'users_document_unique':
      return new DocumentTakenError();
    default:
      return err;
  }
}

function toUser(row: UserEntity): User {
  return User.restore({
    ...row,
    birthDate: new Date(`${row.birthDate}T00:00:00Z`),
  });
}
