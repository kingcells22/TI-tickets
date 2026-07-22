import pkg from 'pg';
const { Pool } = pkg;
import dotenv from 'dotenv';

dotenv.config();

// ************ NUEVO CONSOLE.LOG AQUÍ ************
console.log(`[DB Debug] Usando DATABASE_URL: ${process.env.DATABASE_URL ? '*****' : 'NO CONFIGURADA'}`); // Ocultamos la URL completa por seguridad, pero confirmamos si existe

const pool = new Pool({
  connectionString: process.env.DATABASE_URL
});

export default pool;
