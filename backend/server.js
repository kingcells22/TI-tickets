// Tus importaciones existentes (no se modifican)
import express from 'express';
import cors from 'cors';
import dotenv from 'dotenv';
import ticketRoutes from './routes/tickets.js';
import adminRoutes from './routes/admin.js';
import { Server } from 'socket.io';
import http from 'http';
import pkg from 'bcv-divisas'; // ¡MANTEN ESTA LÍNEA AL PRINCIPIO!

console.log("[DEBUG-ULTIMA-PRUEBA] Este tickets.js SÍ se está ejecutando!"); // <-- Esta línea ya estaba

dotenv.config();
const app = express();
const PORT = process.env.PORT || 3000; // <--- ¡ASEGÚRATE DE QUE ESTA LÍNEA ESTÉ PRESENTE!
app.use(cors());
app.use(express.json());

// Servir archivos estáticos desde frontend/ (no se modifica)
app.use(express.static('frontend'));

// Rutas API existentes (no se modifican)
app.use('/api/tickets', ticketRoutes);
app.use('/api/admin', adminRoutes);

// ****************************************************
// RUTA PARA OBTENER EL PRECIO DEL DÓLAR BCV
// ****************************************************
app.get('/api/dolar-bcv', async (req, res) => {
  try {
    // CAMBIO AQUI: Llama a la función a través de la propiedad '.default'
    const data = await pkg.bcvDolar(); // ¡AQUÍ ESTÁ LA CORRECCIÓN CLAVE!
    console.log("Backend: Esto es lo que devuelve la librería bcv-divisas:", data);

    // La librería retorna un JSON con _dolar, _euro, etc.
    // Enviamos solo el valor del dólar BCV
    res.json({ dolarBCV: data._dolar });
  } catch (error) {
    console.error("Error al obtener el precio del dólar del BCV:", error);
    res.status(500).json({ error: "No se pudo obtener el precio del dólar del BCV." });
  }
});

// Crear servidor HTTP manualmente (no se modifica)
const server = http.createServer(app);

// Configurar Socket.io sobre ese servidor (no se modifica)
const io = new Server(server, {
  cors: { origin: '*' }
});

// Diccionario para chats individuales (no se modifica)
const chatsPorTicket = {};

// Escuchar conexiones Socket.io (no se modifica)
io.on('connection', (socket) => {
  console.log('✅ Cliente conectado vía Socket.io:', socket.id);

  // Asignar a sala por ticket (no se modifica)
  socket.on("unirse_ticket", (ticketID) => {
    const roomName = `ticket_${ticketID}`;
    socket.join(roomName);
    console.log(`📡 Cliente ${socket.id} unido a ${roomName}`);
  });

  // 👉 Recibir mensaje de chat de cliente (no se modifica)
  socket.on("mensaje_chat", (data) => {
    console.log("💬 Mensaje recibido del cliente:", data);
    const roomName = `ticket_${data.ticket}`;
    io.to(roomName).emit("mensaje_chat", data);
  });

  // Emitir tickets nuevos (no se modifica)
  socket.on('nuevo_ticket', (ticket) => {
    io.emit('nuevo_ticket', ticket);
  });

  socket.on("ticket_resuelto", (ticketId) => {
    console.log("✔️ Ticket resuelto:", ticketId);
    io.emit("ticket_resuelto", ticketId); // Notificar a todos los clientes
  });

  socket.on('disconnect', () => {
    console.log('❌ Cliente desconectado:', socket.id);
  });
});

// Iniciar el servidor (no se modifica)
server.listen(PORT, () => { // Usar server.listen en lugar de app.listen
  console.log(`Servidor escuchando en el puerto ${PORT}`);
});