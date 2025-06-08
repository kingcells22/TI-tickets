
# 📑 TI-tickets

Sistema de gestión de tickets de soporte técnico con chat en vivo integrado entre usuarios y administradores. Desarrollado en **Node.js**, **Express**, **Socket.io** y **PostgreSQL**.

## 📦 Requisitos

- Node.js v18 o superior
- PostgreSQL
- Navegador moderno

## 📁 Estructura del proyecto

```
TI-tickets/
├── backend/
│   ├── server.js
│   ├── db.js
│   ├── routes/
│   └── .env
├── frontend/
│   ├── usuario.html
│   ├── panel-admin.html
│   └── js/
├── config.js
└── README.md
```

## ⚙️ Instalación

1. **Clonar repositorio o copiar proyecto**

2. **Instalar dependencias**
```bash
cd TI-tickets/backend
npm install
```

3. **Configurar base de datos**
- Crear una base en PostgreSQL.
- Ejecutar los scripts de creación de tablas (te los tienes que tener en tu entorno o agregar uno simple de tickets).
- Colocar las credenciales en `.env`:
```
DB_USER=tu_usuario
DB_PASSWORD=tu_password
DB_HOST=localhost
DB_PORT=5432
DB_DATABASE=ti_tickets
```

4. **Configurar URL API**
En `frontend/config.js`:
```javascript
const API_URL = "http://TU_IP:3000/api/admin";
const API_URL_TICKETS = "http://TU_IP:3000/api/tickets";
```

## ▶️ Cómo levantar el proyecto

Desde la raíz del proyecto:

```bash
node backend/server.js
```

Si todo sale bien, verás:

```
Servidor corriendo en http://TU_IP:3000
```

## 📲 Acceder desde navegador

- **Usuario:** `http://TU_IP:3000/usuario.html`
- **Admin:** `http://TU_IP:3000/panel-admin.html`

## 📡 Chat en tiempo real

✔️ Cuando un usuario crea un ticket, se activa un botón para abrir chat.  
✔️ El admin recibe los mensajes y puede responder desde su panel en tiempo real.  
✔️ Chat independiente por ticket según su ID.  

## 📌 Notas

- Debes mantener la terminal corriendo el servidor para la conexión Socket.io.
- La URL `TU_IP` debe coincidir en **config.js** y en las conexiones de cliente.
