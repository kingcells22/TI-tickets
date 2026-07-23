import express from 'express';
import jwt from 'jsonwebtoken';
import pool from '../db.js'; 
import { verifyToken } from '../middleware/auth.js';

const router = express.Router();

// 👉 Login con envío correcto de Nombre y Rol al Frontend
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

    // Definimos qué nombre y rol enviar al panel basándonos en el usuario que entra
    let nombreParaElPanel = usuario; // Por defecto (ej. adominguez, sstella)
    let rolParaElPanel = 'tecnico';  // Por defecto todos entran como técnicos

    // Excepciones para los Administradores
    if (usuario === 'knavarro') {
        nombreParaElPanel = 'Kenmerry Navarro';
        rolParaElPanel = 'admin';
    } else if (usuario === 'admin') {
        nombreParaElPanel = 'Administrador General';
        rolParaElPanel = 'admin';
    }

    // AHORA SÍ enviamos todo lo que el frontend necesita para no decir "undefined"
    res.json({ 
        token: token,
        nombre: nombreParaElPanel,
        rol: rolParaElPanel
    });

  } catch (error) {
    console.error('Error en login:', error);
    res.status(500).json({ message: 'Error en el servidor' });
  }
});

// ************ RUTA DE RESOLUCIÓN DE TICKETS - EXACTAMENTE COMO PRODUCCIÓN ************
router.put('/resolve/:id', verifyToken, async (req, res) => {
  const { id } = req.params;
  const { atendido_por, status, solucion } = req.body; 

  console.log(`[Backend Debug - Admin] Contenido completo de req.body:`, req.body);
  console.log(`[Backend Debug - Admin] Recibida petición para resolver ticket ${id}`);
  console.log(`[Backend Debug - Admin] Datos recibidos: atendido_por=${atendido_por}, status=${status}, solucion=${solucion}`);
  console.log(`[Backend Debug - Admin] Valor de 'solucion' justo antes de la DB query:`, solucion);

  try {
    console.log(`[Backend Debug - Admin] Ejecutando UPDATE para ticket ${id} con solucion: "${solucion}"`);
    console.log(`[Backend Debug - Admin] Parámetros: [${atendido_por}, ${status}, ${solucion}, ${id}]`);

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
    
    const updatedTicketResult = await pool.query(
        'SELECT id_ticket, fecha_creacion, nombre, centro, falla, status, atendido_por, fecha_resolucion, solucion FROM tickets WHERE id_ticket = $1',
        [id]
    );

    res.status(200).json({ 
        message: '✅ Ticket actualizado',
        ticket: updatedTicketResult.rows[0] 
    });

  } catch (error) {
    console.error(`[Backend Error - Admin] Error al resolver ticket ${id}:`, error);
    res.status(500).json({ message: 'Error interno del servidor al resolver ticket.' });
  }
});

// ************ RUTA PARA RESUMEN DEL EQUIPO ************
router.get('/reportes', verifyToken, async (req, res) => {
  try {
      const hace7Dias = new Date(Date.now() - 7 * 24 * 60 * 60 * 1000);
      const hoy = new Date();
      let fechaInicioStr = hace7Dias.toLocaleDateString('es-VE');
      let fechaFinStr = hoy.toLocaleDateString('es-VE');

      const result = await pool.query(`
          SELECT atendido_por, COUNT(*) as cantidad_resueltos 
          FROM tickets 
          WHERE status = 'Resuelto' 
          AND fecha_resolucion >= CURRENT_DATE - INTERVAL '7 days'
          GROUP BY atendido_por
      `);

      res.status(200).json({
          fechaInicio: fechaInicioStr,
          fechaFin: fechaFinStr,
          datos: result.rows
      });
  } catch (error) {
      console.error('[Backend Error] Error al generar reporte:', error);
      res.status(500).json({ message: 'Error al generar reporte' });
  }
});

// ************ RUTA PARA REGISTRAR PROYECTOS OTIC ************
router.post('/actividad', verifyToken, async (req, res) => {
  const { titulo, accion, impacto, tecnico } = req.body;
  try {
    await pool.query(
      `INSERT INTO bitacora_actividades 
      (titulo_actividad, descripcion, recomendaciones_estrategicas, tecnico, fecha_actividad) 
      VALUES ($1, $2, $3, $4, CURRENT_DATE)`,
      [titulo, accion, impacto, tecnico]
    );
    res.status(201).json({ message: 'Actividad registrada en bitácora' });
  } catch (error) {
    console.error('[Backend Error] Error al guardar actividad:', error);
    res.status(500).json({ message: 'Error al registrar actividad' });
  }
});

// ************ RUTA PARA GENERAR LA DATA DEL INFORME PDF ************
router.get('/informe-pdf', verifyToken, async (req, res) => {
  const { tipo } = req.query; 
  try {
    let dateConditionTickets = "fecha_resolucion >= CURRENT_DATE - INTERVAL '7 days'";
    let dateConditionActividades = "fecha_actividad >= CURRENT_DATE - INTERVAL '7 days'";
    
    const hace7Dias = new Date(Date.now() - 7 * 24 * 60 * 60 * 1000);
    const hoy = new Date();
    let fechaInicioStr = hace7Dias.toLocaleDateString('es-VE');
    let fechaFinStr = hoy.toLocaleDateString('es-VE');
    let mesTexto = hoy.toLocaleString('es-VE', { month: 'long', year: 'numeric' }).toUpperCase();

    if (tipo === 'mensual') {
      dateConditionTickets = "DATE_TRUNC('month', fecha_resolucion) = DATE_TRUNC('month', CURRENT_DATE)";
      dateConditionActividades = "DATE_TRUNC('month', fecha_actividad) = DATE_TRUNC('month', CURRENT_DATE)";
    }

    const ticketsResult = await pool.query(`
      SELECT id_ticket, nombre, centro, falla, solucion, atendido_por 
      FROM tickets 
      WHERE status = 'Resuelto' AND ${dateConditionTickets}
    `);

    const actividadesResult = await pool.query(`
      SELECT titulo_actividad AS titulo, descripcion AS accion, recomendaciones_estrategicas AS impacto, tecnico 
      FROM bitacora_actividades 
      WHERE ${dateConditionActividades}
    `);

    res.status(200).json({
      fechaInicio: fechaInicioStr,
      fechaFin: fechaFinStr,
      mes_texto: mesTexto,
      nombre_tecnico: req.user?.usuario || 'Especialista OTIC', 
      tickets: ticketsResult.rows,
      actividades: actividadesResult.rows
    });

  } catch (error) {
    console.error('[Backend Error] Error al obtener datos para PDF:', error);
    res.status(500).json({ message: 'Error interno al generar informe' });
  }
});

// ************ RUTA PARA OBTENER TODAS LAS ACTIVIDADES ************
router.get('/actividades', verifyToken, async (req, res) => {
  try {
    const result = await pool.query('SELECT * FROM bitacora_actividades ORDER BY fecha_actividad DESC, id DESC');
    res.status(200).json(result.rows);
  } catch (error) {
    console.error('[Backend Error] Error al obtener actividades:', error);
    res.status(500).json({ message: 'Error al cargar la bitácora' });
  }
});

// ************ RUTA PARA EDITAR UNA ACTIVIDAD (ESTRICTA, SIN ALIAS INNECESARIOS) ************
router.put('/actividad/:id', verifyToken, async (req, res) => {
  const { id } = req.params;
  const { titulo, accion, impacto, tecnico } = req.body; 
  
  try {
    const current = await pool.query('SELECT tecnico FROM bitacora_actividades WHERE id = $1', [id]);
    
    if (current.rows.length === 0) {
        return res.status(404).json({ message: 'Actividad no encontrada' });
    }

    // CANDADO ESTRICTO DE AUTOR
    if (current.rows[0].tecnico !== tecnico) {
        return res.status(403).json({ message: 'Acceso Denegado: Solo el autor original puede editar este registro.' });
    }

    await pool.query(
      `UPDATE bitacora_actividades 
       SET titulo_actividad = $1, descripcion = $2, recomendaciones_estrategicas = $3 
       WHERE id = $4`,
      [titulo, accion, impacto, id]
    );
    res.status(200).json({ message: '✅ Actividad actualizada correctamente' });
  } catch (error) {
    console.error('[Backend Error] Error al editar actividad:', error);
    res.status(500).json({ message: 'Error interno al actualizar bitácora' });
  }
});

export default router;