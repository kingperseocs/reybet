import { MigrationInterface, QueryRunner } from 'typeorm';

/** Misma tabla users que tiene betting, para poder copiar los usuarios sin transformarlos. */
export class CreateUsers1798239600000 implements MigrationInterface {
  async up(queryRunner: QueryRunner): Promise<void> {
    await queryRunner.query(`
      CREATE TABLE users (
        id              uuid        NOT NULL DEFAULT gen_random_uuid(),
        document_type   text        NOT NULL,
        document_number text        NOT NULL,
        first_name      text        NOT NULL,
        last_name       text        NOT NULL,
        birth_date      date        NOT NULL,
        email           text        NOT NULL,
        phone           text        NOT NULL,
        password_hash   text        NOT NULL,
        status          text        NOT NULL DEFAULT 'active',
        created_at      timestamptz NOT NULL DEFAULT now(),
        updated_at      timestamptz NOT NULL DEFAULT now(),

        CONSTRAINT users_pkey PRIMARY KEY (id),
        CONSTRAINT users_document_unique UNIQUE (document_type, document_number),
        CONSTRAINT users_email_unique UNIQUE (email),
        CONSTRAINT users_document_type_check CHECK (document_type IN ('DNI', 'CE', 'PASSPORT')),
        CONSTRAINT users_email_lowercase CHECK (email = lower(email)),
        CONSTRAINT users_status_check CHECK (status IN ('active', 'suspended', 'self_excluded'))
      )
    `);
  }

  async down(queryRunner: QueryRunner): Promise<void> {
    await queryRunner.query('DROP TABLE users');
  }
}