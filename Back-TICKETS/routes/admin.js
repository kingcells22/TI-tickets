import express from 'express';
import jwt from 'jsonwebtoken';
import pool from '../db.js'; // Asegúrate de que la ruta a db.js es correcta
import { verifyToken } from '../middleware/auth.js';

const router = express.Router();

// 👉 Login que consulta en la base de datos
router.post('/login', async (req, res) => {
  const { usuario, password } = req.body;

  try {
    const result = await pool.query(
      'SELECT * FROM admins WHERE usuario = $1 AND password = $2',
      [usuario, password]
    );

    if (result.rows.length === 0) {
      return res.status(401).json({ message: 'Credenciales incorrectas' });
    }

    const token = jwt.sign({ usuario }, process.env.SECRET_KEY, { expiresIn: '8h' });

    res.json({ token });

  } catch (error) {
    console.error('Error en login:', error);
    res.status(500).json({ message: 'Error en el servidor' });
  }
});

// ************ RUTA DE RESOLUCIÓN DE TICKETS - AHORA CORRECTAMENTE EN ADMIN.JS ************
router.put('/resolve/:id', verifyToken, async (req, res) => {
  const { id } = req.params;
  // ************ CAMBIO CRÍTICO AQUÍ: Recibir 'solucion' del cuerpo de la petición ************
  const { atendido_por, status, solucion } = req.body; 

  // ************ CONSOLE.LOGS DE DEPURACIÓN ************
  console.log(`[Backend Debug - Admin] Contenido completo de req.body:`, req.body);
  console.log(`[Backend Debug - Admin] Recibida petición para resolver ticket ${id}`);
  console.log(`[Backend Debug - Admin] Datos recibidos: atendido_por=${atendido_por}, status=${status}, solucion=${solucion}`);
  console.log(`[Backend Debug - Admin] Valor de 'solucion' justo antes de la DB query:`, solucion);

  try {
    console.log(`[Backend Debug - Admin] Ejecutando UPDATE para ticket ${id} con solucion: "${solucion}"`);
    console.log(`[Backend Debug - Admin] Parámetros: [${atendido_por}, ${status}, ${solucion}, ${id}]`);

    // ************ CAMBIO CRÍTICO AQUÍ: Añadir 'solucion' al UPDATE de la base de datos ************
    const updateResult = await pool.query(
      "UPDATE tickets SET atendido_por = $1, status = $2, fecha_resolucion = CURRENT_TIMESTAMP, solucion = $3 WHERE id_ticket = $4",
      [atendido_por, status, solucion, id]
    );

    console.log(`[Backend Debug - Admin] Consulta UPDATE ejecutada. Filas afectadas: ${updateResult.rowCount}`);
    
    if (updateResult.rowCount === 0) {
      console.log(`[Backend Debug - Admin] Ticket ${id} no encontrado para actualizar.`);
      return res.status(404).json({ message: 'Ticket no encontrado' });
    }

    console.log(`[Backend Debug - Admin] Ticket ${id} actualizado correctamente en la BD.`);
    
    // ************ IMPORTANTE: Consulta el ticket de nuevo para devolver el valor REAL de la BD ************
    const updatedTicketResult = await pool.query(
        'SELECT id_ticket, fecha_creacion, nombre, centro, falla, status, atendido_por, fecha_resolucion, solucion FROM tickets WHERE id_ticket = $1',
        [id]
    );

    res.status(200).json({ 
        message: '✅ Ticket actualizado',
        ticket: updatedTicketResult.rows[0] // Devuelve el ticket recién consultado
    });

  } catch (error) {
    console.error(`[Backend Error - Admin] Error al resolver ticket ${id}:`, error);
    res.status(500).json({ message: 'Error interno del servidor al resolver ticket.' });
  }
});

export default router;