# TI-Tickets OTIC v2 (Go + PostgreSQL + Bot de Telegram)

Versión endurecida, agnóstica y de bajo consumo pensada para ejecutarse en **una sola VM** con Docker Compose.

## Documentación de seguimiento
- [CHANGELOG.md](CHANGELOG.md) — Registro cronológico de todos los cambios.
- [docs/SECURITY.md](docs/SECURITY.md) — Matriz de vulnerabilidades v1 → mitigaciones v2 y pendientes.
- [docs/OPERATIONS.md](docs/OPERATIONS.md) — Primer acceso, activación de `@Ticketsoticbot`, backups y operación diaria.

## Arquitectura y presupuesto de recursos
- **`app`** (`alpine:3.21` + binario Go estático con frontend embebido, sin Node ni Nginx ni CDNs):
  - Límite: **`192 MB` RAM / `0.50` vCPU / `100` PIDs**, usuario no-root (`10001`), filesystem `read_only`, `cap_drop: ALL`, `no-new-privileges`.
- **`db`** (`postgres:16-alpine` afinado, **sin puerto expuesto** al exterior, en red interna `otic_db_net`):
  - Límite: **`256 MB` RAM / `0.50` vCPU / `100` PIDs**, `shared_buffers=64MB`, `max_connections=20`.
- **Logs rotados** (`10m × 3` archivos) en ambos contenedores para no llenar el disco.
- **Almacenamiento de capturas** acotado por `MAX_UPLOAD_TOTAL_MB` (default `512 MB`), fuera de la carpeta pública, re-codificadas (elimina EXIF/GPS y bloquea SVG/polyglots).

## Controles de seguridad implementados
- Contraseñas con **Argon2id** (`m=32 MiB, t=2, p=1`, concurrencia acotada) — cero texto plano.
- **Sesiones opacas (256-bit) guardadas por SHA-256 en PostgreSQL** + cookies `HttpOnly; SameSite=Strict` (+ `Secure` en HTTPS) + verificación CSRF (`Origin`/`Referer` + `X-Requested-With`).
- Revocación **instantánea** al pausar/desactivar un técnico o resetear su clave.
- Claves temporales **únicas aleatorias (`crypto/rand`)**, nunca compartidas ni hardcodeadas; cambio obligatorio en el primer ingreso (todas las demás rutas bloqueadas hasta cambiarla).
- **RBAC estricto en el servidor:** estadísticas, reincidencia, gestión de usuarios, sesiones activas, auditoría e informe semanal son exclusivos del rol `admin`.
- Bitácora con candado de autor usando `usuario_id` de la **sesión real** (nunca `req.body`).
- **Frontend 100 % offline (cero CDNs)**, sin `innerHTML` con datos de usuario (anti-XSS), CSP `script-src 'self'`, QR generado localmente por Go e informes PDF nativos vía impresión del navegador (`@media print`).
- **Rate limiting** acotado en memoria por IP para login, creación de tickets y QR.
- **Bot de Telegram** por **long polling** (cero puertos entrantes abiertos), Topics por ticket, enlace con token único SHA-256 y lista blanca estricta de `telegram_user_id`.

## Puesta en marcha local o en VM
1. Copia `.env.example` a `.env` y define una contraseña fuerte en `POSTGRES_PASSWORD`.
2. Levanta el stack:
   ```bash
   docker compose up -d --build
   ```
3. Consulta la clave temporal única del Administrador Mayor (si dejaste `BOOTSTRAP_ADMIN_PASSWORD` vacío):
   ```bash
   docker compose logs app | grep -i "ADMINISTRADOR INICIAL"
   ```
4. Ingresa en `http://localhost:8080/login.html`, cambia la clave obligatoriamente y luego crea a los técnicos (`adominguez`, `aindriago`, `sstella`, etc.) desde **Personal y Accesos**. Cada uno recibirá su propia clave temporal aleatoria única.

## Configurar el Bot de Telegram
1. Crea el bot con `@BotFather` (`/newbot`) y copia el token a `TELEGRAM_BOT_TOKEN`.
2. Crea un **supergrupo privado** para OTIC, activa **Temas (Topics)** y agrega el bot como **Administrador** con permiso para *Gestionar temas*.
3. Obtén el ID del grupo (formato `-100xxxxxxxxxx`) y colócalo en `TELEGRAM_GROUP_ID`.
4. Cada técnico envía `/id` en privado al bot para obtener su `telegram_user_id` numérico; regístralo en **Personal y Accesos → Editar** para autorizar sus botones y respuestas dentro de los temas.
5. Reinicia solo el contenedor de la app:
   ```bash
   docker compose up -d app
   ```

## Despliegue en producción (VM única con HTTPS)
- Mantén `HOST_BIND=127.0.0.1` y pon **Caddy** o **Nginx** delante con TLS automático.
- Cambia en `.env`: `APP_BASE_URL=https://tickets.tu-dominio.tld`, `COOKIE_SECURE=true`, `TRUST_PROXY=true`.
- Programa backups diarios (cron):
  ```bash
  docker exec otic_tickets_db pg_dump -U tickets_app -Fc ti_tickets > /backups/tickets_$(date +%F).backup
  ```
- Para migrar tickets históricos desde v1 sin arrastrar contraseñas en texto plano, revisa `scripts/migrate_legacy.sql`.
