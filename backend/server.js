import express from 'express';
import cors from 'cors';
import dotenv from 'dotenv';
import ticketRoutes from './routes/tickets.js';
import adminRoutes from './routes/admin.js';
import { Server } from 'socket.io';
import http from 'http';
console.log("[DEBUG-ULTIMA-PRUEBA] Este tickets.js SÍ se está ejecutando!"); // <-- AÑADE ESTA LÍNEA

dotenv.config();
const app = express();
app.use(cors());
app.use(express.json());

// Servir archivos estáticos desde frontend/
app.use(express.static('frontend'));

// Rutas API
app.use('/api/tickets', ticketRoutes);
app.use('/api/admin', adminRoutes);

// Crear servidor HTTP manualmente
const server = http.createServer(app);

// Configurar Socket.io sobre ese servidor
const io = new Server(server, {
  cors: { origin: '*' }
});

// Diccionario para chats individuales
const chatsPorTicket = {};

// Escuchar conexiones Socket.io
io.on('connection', (socket) => {
  console.log('✅ Cliente conectado vía Socket.io:', socket.id);

  // Asignar a sala por ticket
  socket.on("unirse_ticket", (ticketID) => {
    const roomName = `ticket_${ticketID}`;
    socket.join(roomName);
    console.log(`📡 Cliente ${socket.id} unido a ${roomName}`);
  });

  // 👉 Recibir mensaje de chat de cliente
  socket.on("mensaje_chat", (data) => {
    console.log("💬 Mensaje recibido del cliente:", data);
    const roomName = `ticket_${data.ticket}`;
    io.to(roomName).emit("mensaje_chat", data);
  });

  // Emitir tickets nuevos
  socket.on('nuevo_ticket', (ticket) => {
    io.emit('nuevo_ticket', ticket);
  });

  socket.on('disconnect', () => {
    console.log('❌ Cliente desconectado:', socket.id);
  });
});

const PORT = 3000;
const HOST = '172.31.25.2';

server.listen(PORT, HOST, () => {
  console.log(`Servidor corriendo en http://${HOST}:${PORT}`);
});
