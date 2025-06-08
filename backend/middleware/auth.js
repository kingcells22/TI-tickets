import jwt from 'jsonwebtoken';

export function verifyToken(req, res, next) {
  const authHeader = req.headers['authorization'];

  if (!authHeader) return res.status(403).json({ message: 'Token no proporcionado' });

  const token = authHeader.split(' ')[1];
  if (!token) return res.status(403).json({ message: 'Token inválido' });

  try {
    jwt.verify(token, process.env.SECRET_KEY);
    next();
  } catch (err) {
    return res.status(403).json({ message: 'Token inválido' });
  }
}
