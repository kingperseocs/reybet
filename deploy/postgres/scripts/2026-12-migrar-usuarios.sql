-- Copia los usuarios de la base betting a la base identity, con los mismos ids y hashes.
-- Se ejecuta conectado a la base identity. Si algo falla, no se copia nada.
-- Se puede volver a correr: los usuarios que ya se copiaron se saltan.
\set ON_ERROR_STOP on

BEGIN;

-- 1. Traer los usuarios de betting a una tabla temporal.
CREATE TEMP TABLE origen (LIKE users) ON COMMIT DROP;

COPY origen (id, document_type, document_number, first_name, last_name, birth_date, email, phone, password_hash, status, created_at, updated_at)
FROM PROGRAM 'psql -U postgres -d betting -c "COPY (SELECT id, document_type, document_number, first_name, last_name, birth_date, email, phone, password_hash, status, created_at, updated_at FROM users) TO STDOUT"';

-- 2. Mismo email o documento, pero otro id: serian dos personas distintas. No se adivina, se aborta.
DO $$
DECLARE
    conflictos int;
BEGIN
    SELECT count(*) INTO conflictos
    FROM origen o
    JOIN users u ON u.id <> o.id
     AND (u.email = o.email
          OR (u.document_type = o.document_type AND u.document_number = o.document_number));

    IF conflictos > 0 THEN
        RAISE EXCEPTION '% conflictos de email o documento con usuarios de identity: no se migra nada', conflictos;
    END IF;
END $$;

-- 3. Copiar los que faltan.
INSERT INTO users (id, document_type, document_number, first_name, last_name, birth_date, email, phone, password_hash, status, created_at, updated_at)
SELECT id, document_type, document_number, first_name, last_name, birth_date, email, phone, password_hash, status, created_at, updated_at
FROM origen
ON CONFLICT (id) DO NOTHING;

-- 4. Resumen: los dos numeros deben ser iguales.
SELECT
    (SELECT count(*) FROM origen)                         AS usuarios_en_betting,
    (SELECT count(*) FROM origen o JOIN users u USING (id)) AS encontrados_en_identity;

COMMIT;