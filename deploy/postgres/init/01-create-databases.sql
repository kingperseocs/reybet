-- Se ejecuta UNA sola vez: cuando el volumen de Postgres está vacío (primer arranque).
-- La base "betting" ya la crea POSTGRES_DB en el docker-compose.
-- Una base por servicio, más su base de tests.
CREATE DATABASE betting_test;
CREATE DATABASE wallet;
CREATE DATABASE wallet_test;
CREATE DATABASE identity;
CREATE DATABASE identity_test;