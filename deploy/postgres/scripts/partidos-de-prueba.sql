-- Crea 3 partidos ficticios para dentro de 3, 5 y 7 dias, con sus cuotas.
-- Se puede ejecutar cuantas veces haga falta: cada vez agrega 3 partidos nuevos.
-- Solo para desarrollo local, en la base "betting".
\set ON_ERROR_STOP on

BEGIN;

INSERT INTO teams (name, short_name) VALUES
    ('Tigres de Prueba', 'TIG'),
    ('Condores de Prueba', 'CON'),
    ('Pumas de Prueba', 'PUM')
ON CONFLICT (name) DO NOTHING;

WITH nuevos_partidos AS (
    INSERT INTO events (home_team_id, away_team_id, starts_at)
    SELECT h.id, a.id, now() + make_interval(days => p.dias)
    FROM (VALUES
        ('Tigres de Prueba', 'Condores de Prueba', 3),
        ('Condores de Prueba', 'Pumas de Prueba', 5),
        ('Pumas de Prueba', 'Tigres de Prueba', 7)
    ) AS p (local, visita, dias)
    JOIN teams h ON h.name = p.local
    JOIN teams a ON a.name = p.visita
    RETURNING id
),
nuevos_mercados AS (
    INSERT INTO markets (event_id, type)
    SELECT e.id, t.type
    FROM nuevos_partidos e
    CROSS JOIN (VALUES ('match_result'), ('total_goals_2_5')) AS t (type)
    RETURNING id, type
)
INSERT INTO selections (market_id, code, odds_milli)
SELECT m.id, c.code, c.odds_milli
FROM nuevos_mercados m
JOIN (VALUES
    ('match_result', 'home', 2100),
    ('match_result', 'draw', 3200),
    ('match_result', 'away', 3500),
    ('total_goals_2_5', 'over', 1850),
    ('total_goals_2_5', 'under', 1950)
) AS c (type, code, odds_milli) ON c.type = m.type;

COMMIT;

SELECT count(*) AS partidos_disponibles
FROM events
WHERE status = 'scheduled' AND starts_at > now();