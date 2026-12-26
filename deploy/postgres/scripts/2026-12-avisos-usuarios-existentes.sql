-- Deja un aviso "usuario registrado" por cada usuario de identity.
-- Sirve para los usuarios que se crearon antes de que existiera la tabla outbox.
-- Se puede repetir: si la billetera ya existe, wallet no hace nada.
INSERT INTO outbox (id, type, payload)
SELECT gen_random_uuid(), 'user.registered', jsonb_build_object('user_id', id)
FROM users;