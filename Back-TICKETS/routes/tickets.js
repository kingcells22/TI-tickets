import express from 'express';
import pool from '../db.js'; 

const router = express.Router();

// Ruta para crear un nuevo ticket (usuarios normales)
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

// ************ NUEVA RUTA: PARA REGISTRO MANUAL DESDE EL PANEL ADMIN ************
router.post('/create-manual', async (req, res) => {
  const { nombre, centro, falla, status, solucion, atendido_por } = req.body;
  const fecha_creacion = new Date();
  const fecha_resolucion = status === 'Resuelto' ? new Date() : null;

  try {
    const result = await pool.query(
      `INSERT INTO tickets 
      (nombre, centro, falla, status, solucion, atendido_por, fecha_creacion, fecha_resolucion) 
      VALUES ($1, $2, $3, $4, $5, $6, $7, $8) 
      RETURNING id_ticket, fecha_creacion, nombre, centro, falla, status, atendido_por, solucion`,
      [nombre, centro, falla, status, solucion, atendido_por, fecha_creacion, fecha_resolucion]
    );
    res.status(201).json(result.rows[0]);
  } catch (error) {
    console.error('[Backend Error] Error al crear ticket manual:', error);
    res.status(500).json({ message: 'Error al registrar ticket manual' });
  }
});

// Ruta para listar tickets con paginación y Filtro de Fechas
router.get('/list', async (req, res) => {
  const page = parseInt(req.query.page) || 1;
  const limit = parseInt(req.query.limit) || 15;
  const offset = (page - 1) * limit;
  const { fechaInicio, fechaFin } = req.query; // Capturamos las fechas del frontend

  // Construimos una condición SQL dinámica
  let whereClause = "1=1"; // Esta es una base siempre verdadera
  let params = [];
  let paramIndex = 1;

  if (fechaInicio) {
      whereClause += ` AND fecha_creacion >= $${paramIndex}`;
      params.push(`${fechaInicio} 00:00:00`);
      paramIndex++;
  }
  if (fechaFin) {
      whereClause += ` AND fecha_creacion <= $${paramIndex}`;
      params.push(`${fechaFin} 23:59:59`);
      paramIndex++;
  }

  try {
    // 1. Contar el total de tickets filtrados
    const countQuery = `SELECT COUNT(*) FROM tickets WHERE ${whereClause}`;
    const totalTicketsResult = await pool.query(countQuery, params);
    const totalTickets = parseInt(totalTicketsResult.rows[0].count);
    const totalPages = Math.ceil(totalTickets / limit);

    // 2. Extraer los tickets filtrados con paginación
    const dataQuery = `
      SELECT id_ticket, fecha_creacion, nombre, centro, falla, status, atendido_por, fecha_resolucion, solucion 
      FROM tickets 
      WHERE ${whereClause}
      ORDER BY fecha_creacion DESC 
      LIMIT $${paramIndex} OFFSET $${paramIndex + 1}
    `;
    
    const queryParams = [...params, limit, offset];
    const ticketsResult = await pool.query(dataQuery, queryParams);

    res.status(200).json({
      tickets: ticketsResult.rows,
      currentPage: page,
      totalPages: totalPages,
      totalTickets: totalTickets
    });
  } catch (error) {
    console.error('Error al obtener los tickets filtrados:', error);
    res.status(500).json({ message: 'Error al obtener tickets' });
  }
});

// Ruta para resolver un ticket
router.put('/admin/resolve/:id', async (req, res) => {
  const { id } = req.params;
  const { atendido_por, status, solucion } = req.body; 

  try {
    const updateResult = await pool.query(
      "UPDATE tickets SET atendido_por = $1, status = $2, fecha_resolucion = CURRENT_TIMESTAMP, solucion = $3 WHERE id_ticket = $4",
      [atendido_por, status, solucion, id]
    );
    
    const updatedTicketResult = await pool.query(
        'SELECT id_ticket, fecha_creacion, nombre, centro, falla, status, atendido_por, fecha_resolucion, solucion FROM tickets WHERE id_ticket = $1',
        [id]
    );

    res.status(200).json({ 
        message: '✅ Ticket actualizado',
        ticket: updatedTicketResult.rows[0]
    });

  } catch (error) {
    console.error(`Error al resolver ticket ${id}:`, error);
    res.status(500).json({ message: 'Error interno al resolver ticket.' });
  }
});

export default router;