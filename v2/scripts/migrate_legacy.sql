-- =====================================================================
-- Guía de migración segura de datos históricos desde TI-Tickets v1
-- NO importa contraseñas en texto plano de la tabla legacy `admins`.
-- =====================================================================
-- 1. Restaura tu backup v1 en un esquema temporal `legacy`:
--      CREATE SCHEMA legacy;
--      (o restaura en una BD temporal y exporta solo `tickets` y, si existe, `bitacora_actividades`)
--
-- 2. Copia los tickets históricos conservando sus IDs originales:
INSERT INTO tickets (
    id_ticket, nombre, oficina, centro, cargo, categoria, falla,
    status, atendido_por, solucion, fecha_creacion, fecha_resolucion
)
SELECT
    l.id_ticket,
    LEFT(COALESCE(NULLIF(TRIM(l.nombre), ''), 'Sin nombre'), 120),
    '',
    LEFT(COALESCE(NULLIF(TRIM(l.centro), ''), 'No especificado'), 120),
    '',
    'Otro',
    COALESCE(l.falla, ''),
    CASE
        WHEN l.status IN ('Por Atender', 'En proceso', 'Resuelto') THEN l.status
        WHEN l.status = 'Pendiente' THEN 'Por Atender'
        ELSE 'Por Atender'
    END,
    l.atendido_por,
    l.solucion,
    COALESCE(l.fecha_creacion, NOW()),
    l.fecha_resolucion
FROM legacy.tickets l
ON CONFLICT (id_ticket) DO NOTHING;

-- 3. Ajusta la secuencia al máximo ID importado:
SELECT setval(
    pg_get_serial_sequence('tickets', 'id_ticket'),
    COALESCE((SELECT MAX(id_ticket) FROM tickets), 1),
    TRUE
);

-- 4. Opcional: vincula los tickets históricos a los nuevos IDs de `usuarios`
--    (una vez que hayas creado a cada técnico desde el Panel Admin Mayor):
-- UPDATE tickets t
-- SET atendido_por_id = u.id
-- FROM usuarios u
-- WHERE t.atendido_por_id IS NULL
--   AND LOWER(TRIM(t.atendido_por)) = LOWER(TRIM(u.nombre_completo));
--
-- 5. Cuando verifiques todo, borra el esquema temporal:
-- DROP SCHEMA legacy CASCADE;
