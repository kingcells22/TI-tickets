import express from 'express';
import pool from '../db.js'; // Asegúrate de que 'pool' sea tu objeto de conexión a la base de datos

const router = express.Router();

// Ruta para crear un nuevo ticket (sin cambios)
router.post('/create', async (req, res) => {
  const { nombre, centro, falla } = req.body;
  const fecha_creacion = new Date();
  const status = 'Por Atender';

  try {
    const result = await pool.query(
      'INSERT INTO tickets (nombre, centro, falla, fecha_creacion, status) VALUES ($1, $2, $3, $4, $5) RETURNING id_ticket, fecha_creacion, status',
      [nombre, centro, falla, fecha_creacion, status]
    );
    res.json(result.rows[0]);
  } catch (error) {
    console.error('Error al crear el ticket:', error);
    res.status(500).json({ message: 'Error al crear el ticket' });
  }
});

// Ruta para listar tickets con paginación
router.get('/list', async (req, res) => {
  const page = parseInt(req.query.page) || 1;
  const limit = parseInt(req.query.limit) || 15;
  const offset = (page - 1) * limit;

  try {
    const totalTicketsResult = await pool.query("SELECT COUNT(*) FROM tickets");
    const totalTickets = parseInt(totalTicketsResult.rows[0].count);
    const totalPages = Math.ceil(totalTickets / limit);

    // ************ CAMBIO CRÍTICO AQUÍ: Añadida 'solucion' a la selección de columnas ************
    const ticketsResult = await pool.query(
      'SELECT id_ticket, fecha_creacion, nombre, centro, falla, status, atendido_por, fecha_resolucion, solucion FROM tickets ORDER BY fecha_creacion DESC LIMIT $1 OFFSET $2',
      [limit, offset]
    );

    res.status(200).json({
      tickets: ticketsResult.rows,
      currentPage: page,
      totalPages: totalPages,
      totalTickets: totalTickets
    });
  } catch (error) {
    console.error('Error al obtener los tickets con paginación:', error);
    res.status(500).json({ message: 'Error al obtener tickets con paginación' });
  }
});

// Ruta para resolver un ticket
router.put('/admin/resolve/:id', async (req, res) => {
  const { id } = req.params;
  
  // ************ NUEVO CONSOLE.LOG AQUÍ: Muestra todo el body que llega ************
  console.log(`[Backend Debug] Contenido completo de req.body:`, req.body);

  const { atendido_por, status, solucion } = req.body; 

  console.log(`[Backend Debug] Recibida petición para resolver ticket ${id}`);
  console.log(`[Backend Debug] Datos recibidos: atendido_por=${atendido_por}, status=${status}, solucion=${solucion}`);

  // ************ NUEVO CONSOLE.LOG AQUÍ: Muestra la variable 'solucion' justo antes de la query ************
  console.log(`[Backend Debug] Valor de 'solucion' justo antes de la DB query:`, solucion);


  try {
    console.log(`[Backend Debug] Ejecutando UPDATE para ticket ${id} con solucion: "${solucion}"`);
    console.log(`[Backend Debug] Parámetros: [${atendido_por}, ${status}, ${solucion}, ${id}]`);

    const updateResult = await pool.query(
      "UPDATE tickets SET atendido_por = $1, status = $2, fecha_resolucion = CURRENT_TIMESTAMP, solucion = $3 WHERE id_ticket = $4",
      [atendido_por, status, solucion, id]
    );

    console.log(`[Backend Debug] Consulta UPDATE ejecutada. Filas afectadas: ${updateResult.rowCount}`);
    
    console.log(`[Backend Debug] Ticket ${id} actualizado correctamente en la BD.`);
    
    // ************ IMPORTANTE: Devuelve el ticket actualizado DESDE LA BASE DE DATOS ************
    // Esto asegura que la respuesta de Postman/Frontend sea la que realmente se guardó.
    const updatedTicketResult = await pool.query(
        'SELECT id_ticket, fecha_creacion, nombre, centro, falla, status, atendido_por, fecha_resolucion, solucion FROM tickets WHERE id_ticket = $1',
        [id]
    );

    res.status(200).json({ 
        message: '✅ Ticket actualizado',
        ticket: updatedTicketResult.rows[0] // Devuelve el ticket recién consultado
    });

  } catch (error) {
    console.error(`[Backend Error] Error al resolver ticket ${id}:`, error);
    res.status(500).json({ message: 'Error interno del servidor al resolver ticket.' });
  }
});

export default router;