# Guía de Operaciones y Primer Acceso — TI-Tickets OTIC v2

## 1. Primer acceso local (Administrador Mayor)
1. Asegúrate de tener Docker Desktop activo. En PowerShell:
   ```powershell
   cd D:\TRABAJO\TI-tickets\v2
   docker compose ps
   ```
   Ambos servicios (`otic_tickets_app` y `otic_tickets_db`) deben mostrar estado `healthy`.
2. Consulta tu **clave temporal única** del usuario `knavarro` (nunca la pegues en chats):
   ```powershell
   docker logs otic_tickets_app | Select-String "ADMINISTRADOR INICIAL"
   ```
   Copia únicamente el valor del campo `password_temporal`.
3. Abre en tu navegador:
   - Portal de usuarios: `http://localhost:8080`
   - Acceso del equipo OTIC: `http://localhost:8080/login.html`
4. Inicia sesión con:
   - **Usuario:** `knavarro`
   - **Contraseña:** la `password_temporal` de los logs.
5. El sistema te llevará **obligatoriamente** a la pantalla **Cambio Obligatorio de Contraseña**:
   - Define tu clave personal (mínimo 10 caracteres, 1 mayúscula, 1 minúscula, 1 número y 1 carácter especial como `. * / - +`).
   - Pulsa **Guardar y Entrar**. Ya verás el **Panel de Administrador Mayor**.
6. Ve a **Personal y Accesos → + Nuevo Técnico / Admin** y crea a tu equipo:
   - `adominguez` — `Anthony Dominguez` — Rol `Técnico`
   - `aindriago` — `Anselmo Indriago` — Rol `Técnico`
   - `sstella` — `Stefano Stella` — Rol `Técnico`
   - Cada uno recibe una **clave temporal única** (cópiala y entrégasela en privado). En su primer login deberán cambiarla obligatoriamente y verán **solo** su vista operativa.

---

## 2. Activar y probar `@Ticketsoticbot`
1. Abre [v2/.env](file:///d:/TRABAJO/TI-tickets/v2/.env) en tu editor y coloca el token de `@BotFather` en:
   ```env
   TELEGRAM_BOT_TOKEN=<TU_TOKEN_PRIVADO>
   ```
2. Envía un mensaje `hola` dentro de tu supergrupo privado con **Temas (Topics)** activados (donde `@Ticketsoticbot` ya sea Administrador con **Manage Topics** y **Send Messages/Media**).
3. Obtén el `TELEGRAM_GROUP_ID` desde tu PowerShell privado:
   ```powershell
   Invoke-RestMethod "https://api.telegram.org/bot<TU_TOKEN_PRIVADO>/getUpdates" | ConvertTo-Json -Depth 6
   ```
   Copia el valor `"chat": { "id": -100xxxxxxxxxx }` y tu `"from": { "id": ... }` en `v2/.env`:
   ```env
   TELEGRAM_GROUP_ID=-100xxxxxxxxxx
   TELEGRAM_ADMIN_USER_IDS=<TU_USER_ID_NUMERICO>
   ```
4. Reinicia solo `app`:
   ```powershell
   cd D:\TRABAJO\TI-tickets\v2
   docker compose up -d app
   docker logs otic_tickets_app --tail 15
   ```
   Verifica que aparezca `"msg":"Bot de Telegram conectado","username":"Ticketsoticbot"` y `"telegram_enabled":true`.
5. **Vinculación de cada técnico:**
   - Cada técnico abre chat privado con `@Ticketsoticbot` y envía **`/id`**.
   - Ingresa ese número en **Personal y Accesos → Editar → Telegram User ID**.
   - > **Importante:** los técnicos deben responder dentro de los temas con su **cuenta personal**, NO como *Administrador anónimo del grupo*, para que el bot pueda verificar su `telegram_user_id`.
6. **Prueba real recomendada:** crea un ticket desde `http://localhost:8080/usuario.html` con una imagen PNG de prueba → verifica que llegue el tema + foto al supergrupo → pulsa `Tomar / En proceso` → abre el enlace de Telegram como usuario → responde en ambos sentidos → cierra con `/resolver Prueba completada`.

---

## 3. Comandos diarios de operación
```powershell
# Ver estado y consumo real de CPU / RAM / PIDs
docker compose ps
docker stats --no-stream otic_tickets_app otic_tickets_db

# Reconstruir tras cambios de código
docker compose up -d --build

# Respaldo de base de datos (PostgreSQL)
docker exec otic_tickets_db pg_dump -U tickets_app -Fc ti_tickets > backup_tickets.dump

# Ver logs recientes
docker logs otic_tickets_app --tail 50
docker logs otic_tickets_db --tail 30

# Apagar sin borrar datos
docker compose down
```

---

## 4. Migrar tickets históricos desde v1
1. Restaura `ti_tickets_backup_pgadmin.backup` en un esquema temporal `legacy` dentro de la BD (o en una BD aparte) y ejecuta `scripts/migrate_legacy.sql`.
2. Nunca importes la tabla antigua `admins` (tiene contraseñas en texto plano).
3. Después de crear los usuarios en v2, ejecuta el `UPDATE` opcional del paso 4 de `migrate_legacy.sql` para enlazar los tickets resueltos históricos a cada técnico en las estadísticas.

---

## 5. Política de seguimiento de cambios
Por cada cambio futuro (código, esquema SQL, seguridad, variables `.env` o diseño):
1. Registrar la entrada en [CHANGELOG.md](file:///d:/TRABAJO/TI-tickets/v2/CHANGELOG.md) con fecha, tipo (`Añadido`, `Cambiado`, `Seguridad`, `Corregido`) y archivos afectados.
2. Si involucra seguridad, actualizar el estado en [SECURITY.md](file:///d:/TRABAJO/TI-tickets/v2/docs/SECURITY.md).
3. Reconstruir y probar antes de desplegar en la VM.
