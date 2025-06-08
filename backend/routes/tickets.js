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
  // Parsea los parámetros de paginación de la URL, con valores por defecto
  const page = parseInt(req.query.page) || 1; // Página actual, por defecto 1
  const limit = parseInt(req.query.limit) || 15; // Tickets por página, por defecto 15
  const offset = (page - 1) * limit; // Calcula el offset para la consulta SQL

  try {
    // Primero, obtenemos el total de tickets para calcular el número total de páginas
    const totalTicketsResult = await pool.query("SELECT COUNT(*) FROM tickets");
    const totalTickets = parseInt(totalTicketsResult.rows[0].count);
    const totalPages = Math.ceil(totalTickets / limit); // Calcula el total de páginas

    // Luego, obtenemos los tickets para la página actual, ordenados por fecha de creación DESC
    // Usamos fecha_creacion DESC para el orden del más reciente al más antiguo.
    const ticketsResult = await pool.query(
      'SELECT id_ticket, fecha_creacion, nombre, centro, falla, status, atendido_por, fecha_resolucion FROM tickets ORDER BY fecha_creacion DESC LIMIT $1 OFFSET $2',
      [limit, offset]
    );

    // ¡ESTO ES CRUCIAL! Enviamos los tickets de la página actual, y la información de paginación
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
// Si esta ruta ya la tienes en 'routes/admin.js', no la dupliques aquí.
// Si no la tienes en admin.js y la necesitas, mantenla aquí.
router.put('/admin/resolve/:id', async (req, res) => {
  const { id } = req.params;
  const { atendido_por, status } = req.body;
  try {
    await pool.query(
      "UPDATE tickets SET atendido_por = $1, status = $2, fecha_resolucion = CURRENT_TIMESTAMP WHERE id_ticket = $3",
      [atendido_por, status, id]
    );
    res.status(200).json({ message: 'Ticket actualizado correctamente.' });
  } catch (error) {
    console.error('Error al resolver ticket:', error);
    res.status(500).json({ message: 'Error interno del servidor al resolver ticket.' });
  }
});

export default router;