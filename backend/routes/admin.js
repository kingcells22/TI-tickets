import express from 'express';
import jwt from 'jsonwebtoken';
import pool from '../db.js';
import { verifyToken } from '../middleware/auth.js';

const router = express.Router();

// 👉 Nuevo login que consulta en la base de datos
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

router.put('/resolve/:id', verifyToken, async (req, res) => {
  const { id } = req.params;
  const { atendido_por, status } = req.body;

  try {
    const result = await pool.query(
      'UPDATE tickets SET status = $1, atendido_por = $2, fecha_resolucion = NOW() WHERE id_ticket = $3 RETURNING *',
      [status, atendido_por, id]
    );

    if (result.rowCount === 0) {
      return res.status(404).json({ message: 'Ticket no encontrado' });
    }

    res.json({ message: '✅ Ticket actualizado', ticket: result.rows[0] });

  } catch (error) {
    console.error('Error al resolver el ticket:', error);
    res.status(500).json({ message: 'Error al resolver el ticket' });
  }
});

export default router;
