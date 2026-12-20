# Registro de Cambios (CHANGELOG) — TI-Tickets OTIC v2

Todas las modificaciones técnicas, de seguridad, arquitectura y configuración quedan registradas en este archivo (formato basado en Keep a Changelog).

---

## [2.2.0] — 2026-12-20

### Añadido / Mejorado
- **Botón "ojito" (mostrar/ocultar contraseña)** en **todos** los campos de clave (`js/app.js`, `css/style.css`): login, cambio obligatorio de primer acceso, confirmación y modal de cambiar mi contraseña (SVG inline 100 % offline, accesible).
- **Rediseño nítido del gráfico de Tendencia últimos 14 días** (`panel-admin.html`, `js/panel.js`, `css/style.css`):
  - Reemplazado el `<canvas width="900">` estirado horizontalmente (causante de letras/números anchos y borrosos en pantallas grandes) por columnas HTML/CSS responsivas con tooltip flotante al pasar el mouse y tipografía real nítida.
- **Distribución de donas 2×2 con scroll oscuro discreto**: elimina la saturación de 4 tarjetas comprimidas y la barra de scroll blanca de Windows en la leyenda de los 10 centros.
- **Tarjetas de ranking limpias** para **Reincidencia por Oficina** y **Reincidencia por Usuario** (posición `#1`, `#2`, barra sutil y píldora de conteo).
- **Vista principal diferenciada al iniciar sesión:**
  - **Administrador Mayor (`knavarro`)** aterriza directamente en **Resumen Ejecutivo y Estadísticas** con barra de accesos rápidos (`Ir a Tickets`, `Gestión de Técnicos`, `Ver como Técnico`, `Ver como Usuario`).
  - **Técnicos** aterrizan directamente en la tabla operativa **Tickets** sin acceso ni visibilidad del menú de Administración Mayor.
- **Botón `Vista de Técnico (Simulación)` exclusivo para Admin Mayor:** oculta temporalmente la sección administrativa y muestra un banner amarillo de simulación para verificar exactamente cómo ven su dashboard los técnicos, con botón para volver a Administrador Mayor.

---

## [2.1.0] — 2026-12-20

### Añadido / Mejorado
- **Estadísticas en gráficos de DONA (SVG interactivo 100 % local, sin CDN)** (`panel-admin.html`, `js/panel.js`, `css/style.css`):
  - 4 donas interactivas por período (**Diario / Semanal / Mensual / Anual**): **Estado de Tickets**, **Tickets Resueltos por Técnico**, **Centros / Departamentos Reportados** y **Categorías / Componentes**.
  - Al pasar el mouse (*hover*) se resalta el segmento, se actualiza el valor central y aparece un tooltip flotante; al hacer **clic** se abre el **panel de detalle (drilldown)** listando únicamente los tickets de esa selección.
- **Catálogo oficial de los 10 centros / departamentos** (`internal/handlers/helpers.go`, `tickets.go`, `admin.go`, `usuario.html`, `panel-admin.html`):
  - `CIES`, `CTM`, `CIMECDI (MECANICA)`, `CSICE`, `ADMINISTRACION`, `PLANIFICACION Y PRESUPUESTO`, `CONTABILIDAD`, `COMUNICACIONES`, `DESPACHO` y `PRESIDENCIA`.
  - Validación estricta en backend para evitar variantes mal escritas que distorsionen las métricas.
  - Nuevos filtros `centro` y `atendido_por_id` en `GET /api/tickets/list` (y comparación de fechas con `::date` acorde a `America/Caracas`).
- **Auditoría legible en español** (`internal/handlers/admin.go`, `panel-admin.html`, `js/panel.js`):
  - Eliminada la columna `Origen / IP` de la tabla visual (la IP sigue almacenándose internamente en la BD para trazabilidad).
  - Reemplazado el JSON crudo de `Detalle` y los códigos internos de `Acción` por descripciones humanas claras en español (`Inicio de sesión`, `Cambio de contraseña`, `Ticket tomado (Telegram)`, `Ticket resuelto (Telegram)`, etc.).
- **Gestión de Técnicos mejorada** (`panel-admin.html`, `js/panel.js`):
  - Renombrado en el menú a **Gestión de Técnicos** con 4 tarjetas resumen (Cuentas activas, En línea, Con Telegram vinculado, Pendientes de cambio de clave).
  - Aclarado el campo **Telegram Chat / User ID del técnico** con instrucciones de vinculación (`/id` a `@Ticketsoticbot`).
- **Vista de Usuario (Simulación) exclusiva para Administrador Mayor** (`usuario.html?preview=1`, `js/usuario.js`, `panel-admin.html`):
  - Permite al admin ver y probar el formulario exactamente como lo recibe un usuario (mostrando un ticket simulado `#999`), sin guardar datos en BD ni enviar alertas a Telegram y sin debilitar `X-Frame-Options: DENY` ni `CSP`.

### Corregido
- Ticks duplicados en el eje Y del gráfico de tendencia de 14 días (`0, 1, 1, 2, 2` → enteros únicos).
- Cálculo de rango de fechas del drilldown en zona horaria local en lugar de UTC.

---

## [2.0.1] — 2026-12-20

### Seguridad añadida
- **Limitación de intentos por usuario en `/api/auth/login`** (`internal/handlers/auth.go`, `cmd/server/main.go`): además del límite por IP (`12/min`, burst `10`), se agregó `userLoginLimiter` (`6/min`, burst `6`) para mitigar ataques distribuidos (*password spraying*) contra cuentas específicas (`knavarro`, `adominguez`, etc.) sin bloqueo permanente.
- **Detección case-insensitive de `multipart/form-data`** en `POST /api/tickets/create` (`internal/handlers/tickets.go`).
- **Archivo `go.sum` y build reproducible (`-mod=readonly`)** en `Dockerfile` para verificación criptográfica de dependencias en cada compilación.
- **Archivo `.gitignore` en la raíz del repositorio** (`d:\TRABAJO\TI-tickets\.gitignore`) para impedir commits accidentales de `node_modules/`, `.env`, `uploads/`, `Backup_db/` y `*.backup` en la rama `Devs`.
- **Rotación preventiva de la clave temporal del Administrador Mayor (`knavarro`)**: al haberse compartido el log anterior en conversación, se regeneran los volúmenes locales para emitir una nueva clave aleatoria única que nunca sale del terminal del propietario.

### Verificación de identidad institucional
- Comprobación SHA-256 exacta entre los activos originales (`Front-TICKETS/frontend/images/`) y los embebidos en `v2/internal/web/static/images/`:
  - `favicon.ico`: `CC8397B76E8DDAF2E68EC3B1CC48AEF807869C181DEABA1464292FB43F36C0F9`
  - `Logo-Negras.png`: `7C05E9468A73446FFDD35C07C7F5C95AB478239D4E7C8A77A9D0C17C0277CAAE`
  - `Logo.png`: `F695E7E3B85B04794F75C52E6971AF96AF346A4B21CAC910AF919E75DE4564B2`

### Documentación agregada
- `v2/CHANGELOG.md` (este registro histórico).
- `v2/docs/SECURITY.md` (matriz de vulnerabilidades v1 → mitigaciones v2 y pendientes operativos).
- `v2/docs/OPERATIONS.md` (guía de primer acceso, configuración de `@Ticketsoticbot`, backups, migración v1 y monitoreo).

### Integración real completada con Telegram Bot (`@Ticketsoticbot`)
- Eliminado del supergrupo el bot de terceros equivocado (`TicketBot`) y agregado el bot correcto **`@Ticketsoticbot`** (`Tickets-otic`) como Administrador con `Manage Topics`.
- Detectado y guardado `TELEGRAM_GROUP_ID=-1005682600543` (`supergroup`, `is_forum=true`, `Tickets-OTIC`) en `v2/.env`.
- Contenedor `otic_tickets_app` reiniciado: `"telegram_enabled": true`, `"Bot de Telegram conectado"`, `"username": "Ticketsoticbot"`.
- **Prueba real end-to-end exitosa:**
  - Creado Ticket `#1` vía `POST /api/tickets/create` con captura PNG real (`201 Created`, `tiene_adjunto: true`).
  - Generado QR PNG local desde `/api/tickets/qr` (`200 OK`, `533 bytes`, `\x89PNG`).
  - Creado automáticamente el **Tema `#8`** (`telegram_topic_id=8`) en `Tickets-OTIC` con alerta HTML escapada, botones inline (`Tomar / En proceso`, `Resolver`) y captura PNG enviada vía `sendPhoto` sin errores en logs.
  - Flujo bidireccional, botones inline y cierre en Telegram confirmados por el propietario.
- **Re-emisión segura de clave temporal de `knavarro`:** al recrearse `otic_tickets_app` para cargar `TELEGRAM_GROUP_ID`, el log del contenedor anterior ya no existía; se regeneró la fila inicial (nunca utilizada) y se reinició `app` para emitir una nueva `password_temporal` única en los logs actuales.

### Pendientes externos (requieren acción del propietario)
- Probar manualmente en Telegram los botones inline, el enlace profundo del Ticket `#1` y `/resolver <solución>`.
- Rotar el token de `@Ticketsoticbot` (`/revoke` en `@BotFather`) y actualizar `v2/.env` tras concluir las pruebas (compartido inicialmente en chat).
- Opcional: restablecer el enlace de invitación del grupo `Tickets-OTIC` (visible en una captura compartida).
- Rotar credenciales y `SECRET_KEY` que quedaron en las ramas legacy `TICKETS` y `pruebas` (`Back-TICKETS/.env` y `Front-TICKETS/Backup_db/ti_tickets_backup_pgadmin.backup`).

---

## [2.0.0] — 2026-12-20

### Arquitectura y cambios mayores
- Creación de la rama Git **`Devs`** dejando intactas `TICKETS` y `pruebas`, `Back-TICKETS/` y `Front-TICKETS/`.
- Refactor completo en **`v2/`** con **Go 1.24 + PostgreSQL 16 Alpine** (binario único estático con frontend embebido via `go:embed`, imagen de `33.7 MB`).
- Contenedores endurecidos y autolimitados en `docker-compose.yml`:
  - `otic_tickets_app`: `192m` RAM, `0.50` vCPU, `100` PIDs, usuario `10001`, `read_only: true`, `cap_drop: [ALL]`, `no-new-privileges`, `tmpfs /tmp`.
  - `otic_tickets_db`: `256m` RAM, `0.50` vCPU, `100` PIDs, red `otic_db_net` (`internal: true`, sin puerto expuesto al host).
  - Rotación de logs `json-file` (`10m × 3`) en ambos contenedores.
- Reemplazo de **Socket.IO** por **Bot de Telegram** (`internal/telegram/bot.go`) con long polling, Topics automáticos por ticket, `sendPhoto`, botones inline (`Tomar / En proceso`, `Resolver` → `/resolver <solución>`), enlace con token SHA-256 y lista blanca estricta por `telegram_user_id`.

### Funcionalidades
- Portal público `usuario.html`: Nombre y Apellido, Nro. Oficina, Centro, Cargo, Categoría/Componente, Falla, captura opcional (PNG/JPEG/WebP máx. 5 MB), aviso de privacidad, confirmación con `#ID`, QR local generado en Go y botón/redirección cancelable a Telegram.
- Autenticación con **Argon2id** + sesiones opacas 256-bit (SHA-256 en BD) + cookies `HttpOnly; SameSite=Strict` + cambio obligatorio de contraseña temporal única en primer ingreso.
- **Panel diferenciado Técnico vs Administrador Mayor (`panel-admin.html`):**
  - Técnico: gestión de tickets, adjuntos, historial Telegram, Ticket Rápido, Bitácora con candado estricto de autor (`usuario_id` de sesión), Mi Informe Mensual realmente filtrado por técnico y cambio de clave.
  - Administrador Mayor: todo lo anterior + Estadísticas (Diario/Semanal/Mensual/Anual), tendencia 14 días, ranking de técnicos, reincidencia por Centro/Oficina/Usuario/Categoría, gestión completa de personal (crear/editar/pausar/activar/reset clave/borrado lógico/estado en línea/`telegram_user_id`), Sesiones Activas, Auditoría e Informe Semanal Ejecutivo imprimible a PDF nativo (`@media print`).
- Frontend **100 % offline** (sin CDNs externos), partículas rojas en Canvas local (`js/particles.js`), codificación UTF-8 limpia y DOM seguro sin `innerHTML`.

### Migración y utilidades
- Esquema completo idempotente en `internal/db/migrations/001_init.sql` (incluye `bitacora_actividades`, `usuarios`, `sesiones`, `tickets`, `ticket_adjuntos`, `ticket_mensajes` y `auditoria`).
- Script de importación histórica segura `scripts/migrate_legacy.sql` (sin arrastrar contraseñas en texto plano).

---

## [0.1.0] — 2026-12-20 (Diagnóstico inicial)
- Auditoría completa de `Back-TICKETS` (Node.js/Express/Socket.IO/pg) y `Front-TICKETS` (HTML/JS vanilla + Nginx), detectando que no estaba hecho en Python/Vue y documentando vulnerabilidades críticas, altas y medias.
- Diagnóstico y puesta en marcha de Docker Desktop `4.103.0` (`Engine 29.10.2`, `Compose v5.8.1`) tras instalación de **WSL `3.1.0.0`**.
