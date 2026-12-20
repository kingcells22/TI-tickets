# Matriz de Seguridad y Seguimiento de Vulnerabilidades — TI-Tickets OTIC

Este documento rastrea cada hallazgo identificado en la auditoría de **v1** y su estado exacto en **v2**.

| # | Hallazgo en v1 | Severidad | Estado en v2 | Mitigación implementada |
|---|---|---|---|---|
| 1 | Contraseñas en texto plano (`admins`) | Crítica | **Cerrado** | Hash **Argon2id** (`m=32 MiB, t=2, p=1`, semáforo máx. 2 simultáneos) en `internal/security/password.go`. |
| 2 | Rutas sin autenticación (`/tickets/list`, `/create-manual`, `/tickets/admin/resolve/:id`) | Crítica | **Cerrado** | Todas las rutas privadas exigen `sessions.RequireAuth` o `RequireAdmin` (`cmd/server/main.go`). |
| 3 | `.env` y backup con datos reales subidos a Git | Crítica (v1) | **Parcial (pendiente en repo antiguo)** | `v2/.env` ignorado por `.gitignore` + `.gitignore` en raíz. **Pendiente:** rotar claves de v1 y limpiar historial de ramas `TICKETS`/`pruebas` si el repo es compartido/público. |
| 4 | XSS almacenado y en chat/PDF (`innerHTML`) | Crítica | **Cerrado** | Cero `innerHTML` con datos de usuario (`textContent` / DOM API), eliminación de `html2pdf.js` (PDF vía `@media print`), `CSP: script-src 'self'`. |
| 5 | Suplantación de autor en bitácora y roles solo en frontend | Crítica | **Cerrado** | Identidad siempre tomada de la sesión en PostgreSQL (`usuario_id`), JSON estricto (`DisallowUnknownFields`), RBAC `RequireAdmin` en backend. |
| 6 | Socket.IO sin autenticación y CORS `*` | Alta | **Cerrado** | Socket.IO eliminado. CORS estricto por lista explícita (`ALLOWED_ORIGINS`) y verificación CSRF (`Origin`/`Referer` + `X-Requested-With`). |
| 7 | Sin revocación de sesiones / JWT en `localStorage` | Alta | **Cerrado** | Sesiones opacas 256-bit (SHA-256 en BD) en cookie `HttpOnly; SameSite=Strict`. Pausar usuario o resetear clave cierra todas sus sesiones al instante (`401`). |
| 8 | Sin rate limiting ni límites de cuerpo/paginación | Alta | **Cerrado** | Rate limiter por IP + por usuario en `/api/auth/login`, por IP en `/api/tickets/create` y `/api/qr`; `MaxBytesReader`, `1 <= limit <= 100`. |
| 9 | Uploads públicos sin control (nuevo requerimiento v2) | Alta | **Cerrado** | Solo PNG/JPEG/WebP, magic bytes, anti-bomba de descompresión, re-codificación que borra EXIF/GPS, bloqueo de SVG, UUID aleatorio, cuota `MAX_UPLOAD_TOTAL_MB`, descarga autenticada con `CSP: sandbox`. |
| 10 | Falta TLS / tráfico HTTP plano | Alta | **Pendiente en despliegue VM** | En local corre en `127.0.0.1:8080`. En la VM de producción debe ponerse detrás de **Caddy/Nginx con HTTPS** y activar `COOKIE_SECURE=true`, `TRUST_PROXY=true`. |
| 11 | Claves compartidas predecibles (`Tickets2027*`) | Media | **Cerrado** | Claves temporales únicas aleatorias (`crypto/rand`, 14–16 chars) mostradas una sola vez y cambio obligatorio en primer ingreso (`403` en todo hasta cambiarla). |
| 12 | `Dockerfile` roto (`node:18-alpine` EOL, rutas malas) y `docker-compose.yml` sin límites | Media | **Cerrado** | Multi-stage `golang:1.24-alpine` → `alpine:3.21` (`33.7 MB`), no-root `10001`, `read_only`, `cap_drop: ALL`, `mem_limit`, `cpus`, `pids_limit`, logs rotados `10m × 3`, `go.sum` con `-mod=readonly`. |
| 13 | CDNs externos (`particles.js`, `html2pdf.js`, `socket.io`) sin SRI | Media | **Cerrado** | Frontend **100 % offline**, cero scripts externos. |
| 14 | Bot de Telegram: abuso de acciones / enumeración de tickets | Media | **Cerrado (verificado en vivo)** | Token validado, `Tickets-OTIC` (`-1005682600543`, `is_forum=true`), bot erróneo `TicketBot` retirado. Tema real (`telegram_topic_id=8`), foto `sendPhoto`, botones y QR PNG verificados. Lista blanca estricta por `telegram_user_id` (`1292808439` en pruebas). |
| 15 | Informe mensual sin filtro de técnico / tabla `bitacora_actividades` ausente en backup | Media | **Cerrado** | Migración `001_init.sql` automática al iniciar; `/api/reports/mensual` filtra estrictamente por `atendido_por_id = u.ID` y `usuario_id = u.ID`. |

## Acciones de seguridad pendientes por el propietario
1. **Rotar secretos de v1:** cambiar contraseña de PostgreSQL de producción y `SECRET_KEY` usados en `Back-TICKETS/.env` (y revisar visibilidad del repo GitHub `kingcells22/TI-tickets`).
2. **Deshabilitar/limpiar archivos sensibles del índice de Git** en `Devs` cuando lo consideres (comando sugerido, **no borra archivos del disco**):
   ```powershell
   git rm --cached Back-TICKETS/.env Front-TICKETS/Backup_db/ti_tickets_backup_pgadmin.backup
   ```
   *(Para purgarlos del historial antiguo en GitHub hace falta `git filter-repo` o recrear el repositorio solo con `v2/`.)*
3. **Finalizar y rotar Telegram Bot:** una vez concluyan las pruebas reales con `@Ticketsoticbot`, ejecutar `/revoke` en `@BotFather` y reemplazar `TELEGRAM_BOT_TOKEN` en `v2/.env` (el token inicial se compartió en el chat). Nunca compartir el nuevo token en chats ni capturas.
4. **En la VM de producción:** desplegar detrás de HTTPS (Caddy o Nginx) con `HOST_BIND=127.0.0.1`, `COOKIE_SECURE=true`, `TRUST_PROXY=true` y `APP_BASE_URL=https://tu-dominio`.
5. **Política de símbolos de contraseña:** si deseas aceptar **exclusivamente** `.*/-+` (además de letras y números), cambia `STRICT_PASSWORD_SYMBOLS=true` en `v2/.env` y recrea `app`.
